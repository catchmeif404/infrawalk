package githubmap

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/catchmeif404/infrawalk/internal/lang"
)

var (
	ErrAuth     = errors.New("github_login")
	ErrRemote   = errors.New("github_request")
	ErrPrivate  = errors.New("private_required")
	ErrPush     = errors.New("push_failed")
	ErrInput    = errors.New("bad_request")
	repoPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_.-]{1,100}$`)
	namePattern = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,99}$`)
	oid         = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

type Request struct {
	Action   string `json:"action"`
	Repo     string `json:"repo"`
	Head     string `json:"head"`
	Branch   string `json:"branch"`
	Version  string `json:"version"`
	Message  string `json:"message"`
	Revision string `json:"revision"`
	Login    string `json:"login"`
}

type Repository struct {
	Name        string `json:"full_name"`
	Private     bool   `json:"private"`
	Branch      string `json:"default_branch"`
	Permissions struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

type Commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Date string `json:"date"`
		} `json:"author"`
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	} `json:"commit"`
}

type Result struct {
	Login     string       `json:"login"`
	Repos     []Repository `json:"repos,omitempty"`
	Repo      *Repository  `json:"repo,omitempty"`
	Head      string       `json:"head,omitempty"`
	Version   string       `json:"version,omitempty"`
	Changes   []Change     `json:"changes"`
	History   []Commit     `json:"history,omitempty"`
	Count     int          `json:"count"`
	Directory string       `json:"directory,omitempty"`
	Open      string       `json:"open,omitempty"`
}

type API func(ctx context.Context, endpoint string, input, output any) error

// gh handles active-account selection and credentials. Only fixed API paths
// and JSON bodies are accepted here. Never return CLI output on errors.
func GitHub(ctx context.Context, endpoint string, input, output any) error {
	args := []string{"api", "--hostname", "github.com", endpoint}
	var stdin bytes.Buffer
	if input != nil {
		args = append(args, "--method", "POST", "--input", "-")
		if err := json.NewEncoder(&stdin).Encode(input); err != nil {
			return ErrInput
		}
	}
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stdin = &stdin
	data, err := cmd.Output()
	if err != nil || json.Unmarshal(data, output) != nil {
		return ErrRemote
	}
	return nil
}

func (api API) Run(ctx context.Context, dir, root string, req Request) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var res Result
	var user struct{ Login string }
	if api(ctx, "user", nil, &user) != nil || user.Login == "" {
		return res, ErrAuth
	}
	res.Login = user.Login
	if req.Action == "list" {
		for page := 1; page <= 10; page++ {
			var repos []Repository
			if err := api(ctx, "user/repos?visibility=private&sort=updated&per_page=100&page="+strconv.Itoa(page), nil, &repos); err != nil {
				return res, err
			}
			for _, r := range repos {
				if r.Private {
					res.Repos = append(res.Repos, r)
				}
			}
			if len(repos) < 100 {
				break
			}
		}
		return res, nil
	}
	if req.Action != "create" && req.Action != "review" && req.Action != "open" && req.Action != "push" {
		return res, ErrInput
	}
	if user.Login != req.Login {
		return res, ErrChanged
	}
	if req.Action == "create" {
		if !namePattern.MatchString(req.Repo) {
			return res, ErrInput
		}
		var created Repository
		if err := api(ctx, "user/repos", map[string]any{"name": req.Repo, "private": true, "auto_init": true}, &created); err != nil {
			return res, err
		}
		if !created.Private || !strings.EqualFold(created.Name, user.Login+"/"+req.Repo) {
			return res, ErrPrivate
		}
		res.Repo = &created
		return res, nil
	}
	if !repoPattern.MatchString(req.Repo) || strings.HasSuffix(req.Repo, "/.") || strings.HasSuffix(req.Repo, "/..") {
		return res, ErrInput
	}
	base := "repos/" + req.Repo
	var repo Repository
	if err := api(ctx, base, nil, &repo); err != nil {
		return res, err
	}
	if !repo.Private || !strings.EqualFold(repo.Name, req.Repo) {
		return res, ErrPrivate
	}
	res.Repo = &repo
	branch := url.QueryEscape(repo.Branch)
	var latest []Commit
	if err := api(ctx, base+"/commits?sha="+branch+"&per_page=1", nil, &latest); err != nil || len(latest) == 0 {
		return res, ErrRemote
	}
	head := latest[0]
	res.Head = head.SHA
	if req.Action == "open" && req.Revision != "" {
		if !oid.MatchString(req.Revision) {
			return res, ErrInput
		}
		if err := api(ctx, base+"/commits/"+req.Revision, nil, &head); err != nil {
			return res, err
		}
	}
	if !oid.MatchString(head.Commit.Tree.SHA) {
		return res, ErrRemote
	}
	remote, err := api.tree(ctx, base, head.Commit.Tree.SHA)
	if err != nil {
		return res, err
	}
	res.Count = len(remote)
	if req.Action == "open" {
		if len(remote) == 0 {
			return res, ErrMissing
		}
		res.Directory, err = api.checkout(ctx, root, base, remote)
		return res, err
	}
	local, err := readMap(dir)
	if err != nil {
		return res, err
	}
	res.Version = local.version()
	res.Changes = changes(local, remote)
	if req.Action == "review" {
		err = api(ctx, base+"/commits?sha="+branch+"&path=infrawalk&per_page=30", nil, &res.History)
		for i := range res.History {
			msg, _, _ := strings.Cut(res.History[i].Commit.Message, "\n")
			res.History[i].Commit.Message = msg
		}
		return res, err
	}
	if req.Head != res.Head || req.Branch != repo.Branch || req.Version != res.Version {
		return res, ErrChanged
	}
	if !repo.Permissions.Push || len(res.Changes) == 0 || strings.TrimSpace(req.Message) == "" || len(req.Message) > 500 {
		return res, ErrInput
	}
	tmp, err := os.MkdirTemp("", "iw-review-*")
	if err != nil {
		return res, ErrInvalid
	}
	defer os.RemoveAll(tmp)
	if err := local.materialize(tmp); err != nil {
		return res, err
	}
	res.Head, err = api.commit(ctx, req, local, res.Changes)
	return res, err
}

func (api API) tree(ctx context.Context, base, sha string) (map[string]string, error) {
	var tree struct {
		Truncated bool
		Tree      []struct {
			Path, Type, Mode, SHA string
			Size                  int
		}
	}
	if err := api(ctx, base+"/git/trees/"+sha+"?recursive=1", nil, &tree); err != nil {
		return nil, err
	}
	if tree.Truncated {
		return nil, ErrLimit
	}
	result := map[string]string{}
	total := 0
	for _, item := range tree.Tree {
		name, ok := strings.CutPrefix(item.Path, prefix)
		if !ok || item.Type == "tree" || !lang.IsMapFile(name) {
			continue
		}
		if !safePath(name) || item.Type != "blob" || item.Mode != "100644" || !oid.MatchString(item.SHA) {
			return nil, ErrInvalid
		}
		total += item.Size
		if total > maxBytes || len(result) >= maxFiles {
			return nil, ErrLimit
		}
		result[name] = item.SHA
	}
	return result, nil
}

func (api API) checkout(ctx context.Context, dir, base string, remote map[string]string) (string, error) {
	data := files{}
	for name, sha := range remote {
		var blob struct {
			Content  string
			Encoding string
		}
		if err := api(ctx, base+"/git/blobs/"+sha, nil, &blob); err != nil {
			return "", err
		}
		raw, err := base64.StdEncoding.DecodeString(blob.Content)
		if err != nil || blob.Encoding != "base64" || blobID(raw) != sha {
			return "", ErrInvalid
		}
		data[name] = raw
	}
	parent := filepath.Join(dir, ".infrawalk")
	if err := os.Mkdir(parent, 0700); err != nil && !os.IsExist(err) {
		return "", ErrInvalid
	}
	if info, err := os.Lstat(parent); err != nil || !info.IsDir() {
		return "", ErrInvalid
	}
	folder, err := os.MkdirTemp(parent, "github-*")
	if err != nil {
		return "", ErrInvalid
	}
	if err := data.materialize(folder); err != nil {
		os.RemoveAll(folder)
		return "", err
	}
	return folder, nil
}

const commitMutation = `mutation($input: CreateCommitOnBranchInput!) {
 createCommitOnBranch(input: $input) { commit { oid } }
}`

func (api API) commit(ctx context.Context, req Request, local files, diff []Change) (string, error) {
	changes := map[string][]map[string]string{}
	for _, d := range diff {
		file := map[string]string{"path": prefix + d.Path}
		if d.Action == "delete" {
			changes["deletions"] = append(changes["deletions"], file)
		} else {
			file["contents"] = base64.StdEncoding.EncodeToString(local[d.Path])
			changes["additions"] = append(changes["additions"], file)
		}
	}
	input := map[string]any{
		"branch":          map[string]string{"repositoryNameWithOwner": req.Repo, "branchName": req.Branch},
		"expectedHeadOid": req.Head,
		"message":         map[string]string{"headline": strings.TrimSpace(req.Message)},
		"fileChanges":     changes,
	}
	var reply struct {
		Data struct {
			CreateCommitOnBranch struct{ Commit struct{ OID string } }
		}
	}
	payload := map[string]any{"query": commitMutation, "variables": map[string]any{"input": input}}
	if api(ctx, "graphql", payload, &reply) != nil || !oid.MatchString(reply.Data.CreateCommitOnBranch.Commit.OID) {
		return "", ErrPush
	}
	return reply.Data.CreateCommitOnBranch.Commit.OID, nil
}
