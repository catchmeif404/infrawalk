package githubmap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewPushAndOpen(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("infrawalk.iw", "infrawalk {}\n")
	write("spaces/next/map.iw.hcl", "external \"test\" {}\n")
	write(".env", "private")
	write("src/ignore.iw", "ignored")
	head := strings.Repeat("a", 40)
	old := []byte("infrawalk { title = \"Previous\" }\n")
	repo := "example/maps"
	private := true
	writes := 0
	api := API(func(_ context.Context, endpoint string, input, output any) error {
		var value any
		switch {
		case endpoint == "user":
			value = map[string]string{"login": "demo"}
		case endpoint == "user/repos":
			body := input.(map[string]any)
			if body["private"] != true || body["auto_init"] != true {
				t.Fatal("unsafe creation")
			}
			value = Repository{Name: "demo/maps", Private: true}
		case endpoint == "repos/"+repo:
			r := Repository{Name: repo, Private: private, Branch: "main"}
			r.Permissions.Push = true
			value = r
		case strings.Contains(endpoint, "/commits?"):
			c := Commit{SHA: head}
			c.Commit.Tree.SHA = head
			value = []Commit{c}
		case strings.Contains(endpoint, "/git/trees/"):
			value = map[string]any{"tree": []any{
				map[string]string{"path": "infrawalk/infrawalk.iw", "sha": blobID(old), "mode": "100644", "type": "blob"},
				map[string]string{"path": "other/app.iw", "sha": blobID(old), "mode": "100644", "type": "blob"},
			}}
		case strings.HasSuffix(endpoint, "/git/blobs/"+blobID(old)):
			value = map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(old)}
		case endpoint == "graphql":
			writes++
			in := input.(map[string]any)["variables"].(map[string]any)["input"].(map[string]any)
			adds := in["fileChanges"].(map[string][]map[string]string)["additions"]
			if in["expectedHeadOid"] != head || len(adds) != 2 || adds[1]["path"] != "infrawalk/spaces/next/map.iw.hcl" {
				t.Fatal("wrong commit")
			}
			head = strings.Repeat("b", 40)
			value = map[string]any{"data": map[string]any{"createCommitOnBranch": map[string]any{"commit": map[string]string{"oid": head}}}}
		default:
			t.Fatalf("unexpected request %s", endpoint)
		}
		raw, _ := json.Marshal(value)
		return json.Unmarshal(raw, output)
	})
	run := func(req Request, want error) Result {
		t.Helper()
		req.Login = "demo"
		req.Repo = repo
		got, err := api.Run(context.Background(), dir, dir, req)
		if !errors.Is(err, want) {
			t.Fatalf("%s: got %v want %v", req.Action, err, want)
		}
		return got
	}
	if _, err := api.Run(context.Background(), dir, dir, Request{Login: "demo", Action: "create", Repo: "maps"}); err != nil {
		t.Fatal(err)
	}
	review := run(Request{Action: "review"}, nil)
	if len(review.Changes) != 2 || review.Changes[0].Action != "modify" || review.Changes[1].Action != "add" {
		t.Fatal(review.Changes)
	}
	push := Request{Action: "push", Branch: "main", Head: head, Version: review.Version, Message: "demo"}
	write("infrawalk.iw", "infrawalk { title = \"changed\" }")
	run(push, ErrChanged)
	write("infrawalk.iw", "infrawalk {}\n")
	run(push, nil)
	run(push, ErrChanged)
	if writes != 1 {
		t.Fatalf("commits: %d", writes)
	}
	opened := run(Request{Action: "open"}, nil)
	check := func(root, expected string) {
		data, err := os.ReadFile(filepath.Join(root, "infrawalk.iw"))
		if err != nil || string(data) != expected {
			t.Fatalf("unexpected content %q: %v", data, err)
		}
	}
	check(opened.Directory, string(old))
	check(dir, "infrawalk {}\n")
	private = false
	run(push, ErrPrivate)
}

func TestInvalidMaps(t *testing.T) {
	for _, name := range []string{"../outside.iw", "a/../../map.iw", "/map.iw", "a\\map.iw", ".git/config.iw", "token.env"} {
		if safePath(name) {
			t.Errorf("accepted %s", name)
		}
	}
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(t.TempDir(), "secret"), filepath.Join(dir, "bad.iw")); err != nil {
		t.Skip(err)
	}
	if _, err := readMap(dir); err == nil {
		t.Fatal("accepted symlink")
	}
	for _, data := range []string{"invalid hcl {", "infrawalk {}\n# ghp_" + strings.Repeat("f", 35)} {
		if err := (files{"infrawalk.iw": []byte(data)}).materialize(t.TempDir()); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
}
