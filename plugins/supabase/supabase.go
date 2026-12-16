// Package supabase is the infrawalk plugin for Supabase: one organization's
// projects, each with its Postgres database, Edge Functions and Storage
// buckets. It only sends GET requests and never calls the endpoints that
// return API keys or secrets.
package supabase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/plugin"
)

// Name is the source type: source "supabase" "<name>" {}.
const Name = "supabase"

// TokenEnv is the default variable that holds the access token.
const TokenEnv = "SUPABASE_ACCESS_TOKEN"

// DefaultBaseURL is the Supabase Management API.
const DefaultBaseURL = "https://api.supabase.com"

// Config keys.
const (
	ConfigOrganization = "organization_id"
	ConfigProject      = "project_ref"
)

const scope = "global"

// Platform values written on resources.
const (
	platformProject   = "supabase"
	platformPostgres  = "supabase-postgres"
	platformFunctions = "supabase-edge-functions"
	platformStorage   = "supabase-storage"
)

// Plugin reads one Supabase organization.
type Plugin struct {
	BaseURL   string
	Transport http.RoundTripper
	Version   string
}

// Describe implements plugin.Plugin.
func (p Plugin) Describe() plugin.Description {
	return plugin.Description{
		Name:        Name,
		Version:     p.Version,
		Description: "Supabase: projects, Postgres, Edge Functions, Storage buckets. GET requests only; API keys and secrets are never requested.",
		TokenEnv:    TokenEnv,
		Config: []plugin.ConfigField{
			{Name: ConfigOrganization, Description: "organization to read; needed only when the token can see several"},
			{Name: ConfigProject, Description: "read only this project (its ref)"},
		},
	}
}

type httpError struct {
	Status int
	Body   string
}

func (e *httpError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Body) }

func forbidden(err error) bool {
	var he *httpError
	return errors.As(err, &he) && (he.Status == http.StatusForbidden || he.Status == http.StatusUnauthorized)
}

type client struct {
	base, token string
	http        *http.Client
}

// maxErrorBody keeps error messages short.
const maxErrorBody = 300

func (c *client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var buf strings.Builder
		_, _ = fmt.Fprint(&buf, res.Status)
		var body struct {
			Message string `json:"message"`
		}
		if json.NewDecoder(res.Body).Decode(&body) == nil && body.Message != "" {
			buf.Reset()
			buf.WriteString(body.Message)
		}
		msg := buf.String()
		if len(msg) > maxErrorBody {
			msg = msg[:maxErrorBody]
		}
		return &httpError{Status: res.StatusCode, Body: msg}
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("%s: unexpected response: %w", path, err)
	}
	return nil
}

type organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type project struct {
	ID             string `json:"id"`
	Ref            string `json:"ref"`
	OrganizationID string `json:"organization_id"`
	Name           string `json:"name"`
	Region         string `json:"region"`
	Status         string `json:"status"`
	Database       struct {
		Version        string `json:"version"`
		PostgresEngine string `json:"postgres_engine"`
	} `json:"database"`
}

func (p project) ref() string {
	if p.Ref != "" {
		return p.Ref
	}
	return p.ID
}

type function struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	VerifyJWT bool   `json:"verify_jwt"`
}

type bucket struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Public bool   `json:"public"`
}

// Collect implements plugin.Plugin.
func (p Plugin) Collect(ctx context.Context, src plugin.Source) (plugin.CollectResponse, error) {
	token, err := plugin.Token(src, TokenEnv)
	if err != nil {
		return plugin.CollectResponse{}, err
	}
	base := p.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	c := &client{base: strings.TrimSuffix(base, "/"), token: token, http: plugin.ReadOnlyClient(p.Transport)}

	var orgs []organization
	if err := c.get(ctx, "/v1/organizations", &orgs); err != nil {
		return plugin.CollectResponse{}, fmt.Errorf("listing organizations: %w (the token needs Organization read access)", err)
	}
	org, err := pickOrg(orgs, src.Config[ConfigOrganization])
	if err != nil {
		return plugin.CollectResponse{}, err
	}

	var projects []project
	if err := c.get(ctx, "/v1/projects", &projects); err != nil {
		return plugin.CollectResponse{}, fmt.Errorf("listing projects: %w (the token needs Projects read access)", err)
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].ref() < projects[j].ref() })

	orgLabel := "supabase:org/" + org.ID
	var blocks []plugin.Block
	var warnings []string
	var attrs []plugin.Attr
	attrs = plugin.Str(attrs, "provider", Name)
	attrs = plugin.Str(attrs, "title", org.Name)
	blocks = append(blocks, plugin.Block{Kind: "account", Label: orgLabel, Attrs: attrs})

	only := src.Config[ConfigProject]
	for _, pr := range projects {
		ref := pr.ref()
		if pr.OrganizationID != "" && pr.OrganizationID != org.ID || (only != "" && ref != only) {
			continue
		}
		projLabel := "supabase:project/" + ref
		var pa []plugin.Attr
		pa = plugin.Str(pa, "title", pr.Name)
		pa = plugin.Str(pa, "account", orgLabel)
		pa = plugin.Str(pa, "platform", platformProject)
		pa = plugin.Str(pa, "region", pr.Region)
		pa = plugin.Str(pa, "status", pr.Status)
		pa = plugin.Str(pa, "url", "https://"+ref+".supabase.co")
		blocks = append(blocks, plugin.Block{Kind: "project", Label: projLabel, Attrs: pa})

		var da []plugin.Attr
		da = plugin.Str(da, "title", "Postgres")
		da = plugin.Str(da, "project", projLabel)
		da = plugin.Str(da, "platform", platformPostgres)
		da = plugin.Str(da, "engine", "postgres")
		da = plugin.Str(da, "version", pr.Database.Version)
		blocks = append(blocks, plugin.Block{Kind: "database", Label: projLabel + "/database", Attrs: da})

		var fns []function
		if err := c.get(ctx, "/v1/projects/"+url.PathEscape(ref)+"/functions", &fns); err != nil {
			warnings = append(warnings, warning("Edge Functions of "+pr.Name, err))
		}
		for _, f := range fns {
			title := f.Name
			if title == "" {
				title = f.Slug
			}
			var fa []plugin.Attr
			fa = plugin.Str(fa, "title", title)
			fa = plugin.Str(fa, "project", projLabel)
			fa = plugin.Str(fa, "platform", platformFunctions)
			fa = plugin.Str(fa, "runtime", "deno")
			fa = plugin.Str(fa, "status", f.Status)
			fa = plugin.Str(fa, "url", "https://"+ref+".supabase.co/functions/v1/"+f.Slug)
			blocks = append(blocks, plugin.Block{Kind: "function", Label: projLabel + "/function/" + f.Slug, Attrs: fa})
		}

		var buckets []bucket
		if err := c.get(ctx, "/v1/projects/"+url.PathEscape(ref)+"/storage/buckets", &buckets); err != nil {
			warnings = append(warnings, warning("Storage buckets of "+pr.Name, err))
		}
		for _, b := range buckets {
			var ba []plugin.Attr
			ba = plugin.Str(ba, "title", b.Name)
			ba = plugin.Str(ba, "project", projLabel)
			ba = plugin.Str(ba, "platform", platformStorage)
			ba = plugin.Bool(ba, "public_access_blocked", !b.Public)
			blocks = append(blocks, plugin.Block{Kind: "bucket", Label: projLabel + "/bucket/" + b.ID, Attrs: ba})
		}
	}
	return plugin.CollectResponse{Account: org.ID, Files: []plugin.File{{Scope: scope, Blocks: blocks}}, Warnings: warnings}, nil
}

func warning(what string, err error) string {
	if forbidden(err) {
		return fmt.Sprintf("%s: the token cannot read it (%v)", what, err)
	}
	return fmt.Sprintf("%s: %v", what, err)
}

func pickOrg(orgs []organization, want string) (organization, error) {
	if want != "" {
		for _, o := range orgs {
			if o.ID == want {
				return o, nil
			}
		}
		return organization{}, fmt.Errorf("the token cannot see organization %s", want)
	}
	switch len(orgs) {
	case 0:
		return organization{}, fmt.Errorf("the token sees no organization")
	case 1:
		return orgs[0], nil
	}
	var names []string
	for _, o := range orgs {
		names = append(names, fmt.Sprintf("%s (%s)", o.Name, o.ID))
	}
	return organization{}, fmt.Errorf("the token sees several organizations; set config { %s = \"...\" } to one of: %s", ConfigOrganization, strings.Join(names, ", "))
}
