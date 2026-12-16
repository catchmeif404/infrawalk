// Package railway is the infrawalk plugin for Railway: a workspace's projects,
// and in one environment of each, its services, databases, caches and
// buckets. Railway's API is GraphQL and its tokens cannot be made read-only,
// so the plugin's HTTP client only lets GraphQL queries through (no
// mutations). Variables are never requested: they hold secret values.
package railway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/catchmeif404/infrawalk/plugin"
)

// Name is the source type: source "railway" "<name>" {}.
const Name = "railway"

// TokenEnv is the default variable that holds an account or workspace token.
const TokenEnv = "RAILWAY_API_TOKEN"

// DefaultEndpoint is Railway's public GraphQL API.
const DefaultEndpoint = "https://backboard.railway.com/graphql/v2"

// Config keys.
const (
	ConfigWorkspace   = "workspace_id"
	ConfigProject     = "project_id"
	ConfigEnvironment = "environment"
)

// DefaultEnvironment is read when the source names none.
const DefaultEnvironment = "production"

const scope = "global"

// Platform values written on resources.
const (
	platformProject = "railway"
	platformService = "railway"
	platformBucket  = "railway-buckets"
)

// pageSize is the "first" argument of every connection.
const pageSize = 100

// Plugin reads one Railway workspace.
type Plugin struct {
	Endpoint  string
	Transport http.RoundTripper
	Version   string
}

// Describe implements plugin.Plugin.
func (p Plugin) Describe() plugin.Description {
	return plugin.Description{
		Name:    Name,
		Version: p.Version,
		Description: "Railway: projects, services (by image: app, database, cache), domains, buckets in one environment. " +
			"GraphQL queries only; variables are never requested.",
		TokenEnv: TokenEnv,
		Config: []plugin.ConfigField{
			{Name: ConfigWorkspace, Description: "workspace to read; needed only when the token can see several"},
			{Name: ConfigProject, Description: "read only this project"},
			{Name: ConfigEnvironment, Description: "environment to read in each project (default production)"},
			{Name: ConfigAuth, Description: `"token" (default: the token_env variable) or "railway-cli" to borrow this machine's Railway CLI login`},
		},
	}
}

// Queries. They name only the fields the map needs; never variables,
// config, tokens or anything that could carry a secret value.
const (
	queryWorkspaces = `query Workspaces {
  me { workspaces { id name } }
}`
	queryProjects = `query Projects($workspaceId: String, $first: Int) {
  projects(workspaceId: $workspaceId, first: $first) {
    edges { node { id name workspace { id name } } }
  }
}`
	queryProject = `query Project($id: String!, $first: Int) {
  project(id: $id) {
    id
    name
    workspace { id name }
    environments(first: $first) { edges { node { id name isEphemeral } } }
    buckets(first: $first) { edges { node { id name } } }
  }
}`
	queryEnvironment = `query Environment($id: String!, $first: Int) {
  environment(id: $id) {
    id
    serviceInstances(first: $first) {
      edges { node {
        serviceId
        serviceName
        region
        numReplicas
        source { image repo }
        latestDeployment { status }
        domains { serviceDomains { domain } customDomains { domain } }
      } }
    }
  }
}`
)

type gqlError struct{ Message string }

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

type client struct {
	endpoint, token string
	http            *http.Client
}

// errForbidden marks answers that mean the token lacks access.
var errForbidden = errors.New("not authorized")

func (c *client) query(ctx context.Context, q string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": q, "variables": vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "infrawalk-plugin-railway")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: HTTP %d", errForbidden, res.StatusCode)
	}
	var r gqlResponse
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return fmt.Errorf("HTTP %d: unreadable response", res.StatusCode)
	}
	if len(r.Errors) > 0 {
		msg := r.Errors[0].Message
		if strings.Contains(strings.ToLower(msg), "not authorized") {
			return fmt.Errorf("%w: %s", errForbidden, msg)
		}
		return errors.New(msg)
	}
	return json.Unmarshal(r.Data, out)
}

type workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type projectNode struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Workspace workspace `json:"workspace"`
}

type edges[T any] struct {
	Edges []struct {
		Node T `json:"node"`
	} `json:"edges"`
}

func (e edges[T]) nodes() []T {
	out := make([]T, len(e.Edges))
	for i, x := range e.Edges {
		out[i] = x.Node
	}
	return out
}

type environment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IsEphemeral bool   `json:"isEphemeral"`
}

type bucket struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type projectDetail struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Workspace    workspace          `json:"workspace"`
	Environments edges[environment] `json:"environments"`
	Buckets      edges[bucket]      `json:"buckets"`
}

type domain struct {
	Domain string `json:"domain"`
}

type serviceInstance struct {
	ServiceID   string `json:"serviceId"`
	ServiceName string `json:"serviceName"`
	Region      string `json:"region"`
	NumReplicas int    `json:"numReplicas"`
	Source      struct {
		Image string `json:"image"`
		Repo  string `json:"repo"`
	} `json:"source"`
	LatestDeployment struct {
		Status string `json:"status"`
	} `json:"latestDeployment"`
	Domains struct {
		ServiceDomains []domain `json:"serviceDomains"`
		CustomDomains  []domain `json:"customDomains"`
	} `json:"domains"`
}

// Collect implements plugin.Plugin.
func (p Plugin) Collect(ctx context.Context, src plugin.Source) (plugin.CollectResponse, error) {
	var token string
	var err error
	switch src.Config[ConfigAuth] {
	case AuthCLI:
		token, err = cliLogin(time.Now())
	case "", "token":
		token, err = plugin.Token(src, TokenEnv)
	default:
		err = fmt.Errorf("config %s must be \"token\" or %q", ConfigAuth, AuthCLI)
	}
	if err != nil {
		return plugin.CollectResponse{}, err
	}
	endpoint := p.Endpoint
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	c := &client{endpoint: endpoint, token: token, http: plugin.GraphQLQueryOnlyClient(endpoint, p.Transport)}
	envName := src.Config[ConfigEnvironment]
	if envName == "" {
		envName = DefaultEnvironment
	}

	projects, err := p.projects(ctx, c, src)
	if err != nil {
		return plugin.CollectResponse{}, err
	}
	ws, err := pickWorkspace(projects, src.Config[ConfigWorkspace])
	if err != nil {
		return plugin.CollectResponse{}, err
	}

	wsLabel := "railway:workspace/" + ws.ID
	var a []plugin.Attr
	a = plugin.Str(a, "provider", Name)
	a = plugin.Str(a, "title", ws.Name)
	blocks := []plugin.Block{{Kind: "account", Label: wsLabel, Attrs: a}}
	var warnings []string

	for _, pr := range projects {
		if pr.Workspace.ID != ws.ID {
			continue
		}
		var detail struct {
			Project projectDetail `json:"project"`
		}
		if err := c.query(ctx, queryProject, map[string]any{"id": pr.ID, "first": pageSize}, &detail); err != nil {
			warnings = append(warnings, fmt.Sprintf("project %s: %v", pr.Name, err))
			continue
		}
		env, ok := pickEnvironment(detail.Project.Environments.nodes(), envName)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("project %s has no environment %q", pr.Name, envName))
			continue
		}
		projLabel := "railway:project/" + pr.ID
		var pa []plugin.Attr
		pa = plugin.Str(pa, "title", pr.Name)
		pa = plugin.Str(pa, "account", wsLabel)
		pa = plugin.Str(pa, "platform", platformProject)
		pa = plugin.Map(pa, "tags", map[string]string{"environment": env.Name})
		blocks = append(blocks, plugin.Block{Kind: "project", Label: projLabel, Attrs: pa})

		for _, b := range detail.Project.Buckets.nodes() {
			var ba []plugin.Attr
			ba = plugin.Str(ba, "title", b.Name)
			ba = plugin.Str(ba, "project", projLabel)
			ba = plugin.Str(ba, "platform", platformBucket)
			blocks = append(blocks, plugin.Block{Kind: "bucket", Label: projLabel + "/bucket/" + b.ID, Attrs: ba})
		}

		var envRes struct {
			Environment struct {
				ServiceInstances edges[serviceInstance] `json:"serviceInstances"`
			} `json:"environment"`
		}
		if err := c.query(ctx, queryEnvironment, map[string]any{"id": env.ID, "first": pageSize}, &envRes); err != nil {
			warnings = append(warnings, fmt.Sprintf("services of %s/%s: %v", pr.Name, env.Name, err))
			continue
		}
		for _, si := range envRes.Environment.ServiceInstances.nodes() {
			blocks = append(blocks, serviceBlock(projLabel, si))
		}
	}
	return plugin.CollectResponse{Account: ws.ID, Files: []plugin.File{{Scope: scope, Blocks: blocks}}, Warnings: warnings}, nil
}

func (p Plugin) projects(ctx context.Context, c *client, src plugin.Source) ([]projectNode, error) {
	if id := src.Config[ConfigProject]; id != "" {
		var r struct {
			Project projectNode `json:"project"`
		}
		if err := c.query(ctx, queryProject, map[string]any{"id": id, "first": 1}, &r); err != nil {
			return nil, fmt.Errorf("reading project %s: %w", id, err)
		}
		return []projectNode{r.Project}, nil
	}
	vars := map[string]any{"first": pageSize}
	ws := src.Config[ConfigWorkspace]
	if ws == "" {
		// Account tokens and CLI logins only list projects of a named
		// workspace; a workspace token may not answer `me` and lists its own.
		found, err := workspaces(ctx, c)
		switch {
		case err == nil && len(found) == 1:
			ws = found[0].ID
		case err == nil && len(found) > 1:
			var names []string
			for _, w := range found {
				names = append(names, fmt.Sprintf("%s (%s)", w.Name, w.ID))
			}
			return nil, fmt.Errorf("the token sees several workspaces; set config { %s = \"...\" } to one of: %s", ConfigWorkspace, strings.Join(names, ", "))
		}
	}
	if ws != "" {
		vars["workspaceId"] = ws
	}
	var r struct {
		Projects edges[projectNode] `json:"projects"`
	}
	if err := c.query(ctx, queryProjects, vars, &r); err != nil {
		return nil, fmt.Errorf("listing projects: %w (use an account or workspace token)", err)
	}
	out := r.Projects.nodes()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func workspaces(ctx context.Context, c *client) ([]workspace, error) {
	var r struct {
		Me struct {
			Workspaces []workspace `json:"workspaces"`
		} `json:"me"`
	}
	if err := c.query(ctx, queryWorkspaces, nil, &r); err != nil {
		return nil, err
	}
	return r.Me.Workspaces, nil
}

func pickWorkspace(projects []projectNode, want string) (workspace, error) {
	seen := map[string]workspace{}
	for _, p := range projects {
		seen[p.Workspace.ID] = p.Workspace
	}
	if want != "" {
		if w, ok := seen[want]; ok {
			return w, nil
		}
		return workspace{}, fmt.Errorf("the token sees no project in workspace %s", want)
	}
	switch len(seen) {
	case 0:
		return workspace{}, fmt.Errorf("the token sees no project")
	case 1:
		for _, w := range seen {
			return w, nil
		}
	}
	var names []string
	for _, w := range seen {
		names = append(names, fmt.Sprintf("%s (%s)", w.Name, w.ID))
	}
	sort.Strings(names)
	return workspace{}, fmt.Errorf("the token sees several workspaces; set config { %s = \"...\" } to one of: %s", ConfigWorkspace, strings.Join(names, ", "))
}

func pickEnvironment(envs []environment, name string) (environment, bool) {
	for _, e := range envs {
		if strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return environment{}, false
}

// Images recognized as databases and caches; everything else is a service.
var (
	databaseImage = regexp.MustCompile(`(?i)(^|/)(postgres|postgis|timescale|pgvector|mysql|mariadb|mongo)[^/]*(:|$)`)
	cacheImage    = regexp.MustCompile(`(?i)(^|/)(redis|valkey|dragonfly|keydb|memcached)[^/]*(:|$)`)
	engineName    = regexp.MustCompile(`(?i)(postgres|mysql|mariadb|mongo|redis|valkey|dragonfly|keydb|memcached)`)
)

func serviceBlock(projLabel string, si serviceInstance) plugin.Block {
	label := projLabel + "/service/" + si.ServiceID
	image := si.Source.Image
	kind := "service"
	switch {
	case databaseImage.MatchString(image):
		kind = "database"
	case cacheImage.MatchString(image):
		kind = "cache"
	}
	var a []plugin.Attr
	a = plugin.Str(a, "title", si.ServiceName)
	a = plugin.Str(a, "project", projLabel)
	a = plugin.Str(a, "platform", platformService)
	if kind == "service" {
		src := image
		if src == "" && si.Source.Repo != "" {
			src = "github.com/" + si.Source.Repo
		}
		a = plugin.Str(a, "image", src)
		a = plugin.Str(a, "region", si.Region)
		a = plugin.Str(a, "status", strings.ToLower(si.LatestDeployment.Status))
		if si.NumReplicas > 0 {
			a = plugin.Num(a, "desired", float64(si.NumReplicas))
		}
		var routes []string
		for _, d := range si.Domains.CustomDomains {
			routes = append(routes, d.Domain)
		}
		for _, d := range si.Domains.ServiceDomains {
			routes = append(routes, d.Domain)
		}
		a = plugin.List(a, "routes", routes)
	} else {
		a = plugin.Str(a, "engine", strings.ToLower(engineName.FindString(image)))
	}
	return plugin.Block{Kind: kind, Label: label, Attrs: a}
}
