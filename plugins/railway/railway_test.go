package railway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/catchmeif404/infrawalk/internal/syncer"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/catchmeif404/infrawalk/plugins/railway"
)

// Fake workspace data only.
const (
	ws      = "ws-0001"
	project = "prj-0001"
	prod    = "env-prod"
)

// secretFields must never appear in a query: they return secret values.
var secretFields = regexp.MustCompile(`\b(variables|config|clearanceTokens|token)\b\s*[({]`)

type fakeAPI struct {
	mu      sync.Mutex
	queries []string
	other   bool // a second workspace is visible
	// wsToken behaves like a workspace token: no `me`, projects without a
	// workspace ID. Otherwise it behaves like an account token or CLI login:
	// `me` works and projects needs a workspace ID.
	wsToken bool
}

func (f *fakeAPI) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		f.mu.Lock()
		f.queries = append(f.queries, req.Query)
		f.mu.Unlock()
		var data string
		notAuthorized := `{"data":null,"errors":[{"message":"Not Authorized"}]}`
		switch {
		case strings.Contains(req.Query, "query Workspaces"):
			if f.wsToken {
				_, _ = w.Write([]byte(notAuthorized))
				return
			}
			other := ""
			if f.other {
				other = `,{"id":"ws-9","name":"Other"}`
			}
			data = `{"me":{"workspaces":[{"id":"` + ws + `","name":"Demo"}` + other + `]}}`
		case strings.Contains(req.Query, "query Projects"):
			if _, named := req.Variables["workspaceId"]; !named && !f.wsToken {
				_, _ = w.Write([]byte(notAuthorized))
				return
			}
			other := ""
			if f.other {
				other = `,{"node":{"id":"prj-9","name":"elsewhere","workspace":{"id":"ws-9","name":"Other"}}}`
			}
			data = `{"projects":{"edges":[{"node":{"id":"` + project + `","name":"demo-store","workspace":{"id":"` + ws + `","name":"Demo"}}}` + other + `]}}`
		case strings.Contains(req.Query, "query Project"):
			data = `{"project":{"id":"` + project + `","name":"demo-store","workspace":{"id":"` + ws + `","name":"Demo"},
				"environments":{"edges":[{"node":{"id":"env-staging","name":"staging"}},{"node":{"id":"` + prod + `","name":"production"}}]},
				"buckets":{"edges":[{"node":{"id":"bkt-1","name":"demo-uploads"}}]}}}`
		case strings.Contains(req.Query, "query Environment"):
			data = `{"environment":{"id":"` + prod + `","serviceInstances":{"edges":[
				{"node":{"serviceId":"svc-api","serviceName":"api","region":"asia-southeast1","numReplicas":2,"source":{"repo":"demo/store-api"},
				  "latestDeployment":{"status":"SUCCESS"},"domains":{"serviceDomains":[{"domain":"api-demo.up.railway.app"}],"customDomains":[{"domain":"api.demo.example"}]}}},
				{"node":{"serviceId":"svc-pg","serviceName":"Postgres","source":{"image":"ghcr.io/railwayapp-templates/postgres-ssl:16"},"domains":{"serviceDomains":[],"customDomains":[]}}},
				{"node":{"serviceId":"svc-redis","serviceName":"Redis","source":{"image":"bitnami/redis:7.2"},"domains":{"serviceDomains":[],"customDomains":[]}}},
				{"node":{"serviceId":"svc-worker","serviceName":"worker","source":{"image":"ghcr.io/demo/worker:1.0"},"latestDeployment":{"status":"CRASHED"},"domains":{"serviceDomains":[],"customDomains":[]}}}
			]}}}`
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"data":` + data + `}`))
	})
}

func collect(t *testing.T, api *fakeAPI, cfg map[string]string) (plugin.CollectResponse, error) {
	t.Helper()
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("TEST_RW_TOKEN", "test-token")
	return railway.Plugin{Endpoint: srv.URL}.Collect(context.Background(), plugin.Source{TokenEnv: "TEST_RW_TOKEN", Config: cfg})
}

func TestCollect(t *testing.T) {
	api := &fakeAPI{}
	res, err := collect(t, api, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range api.queries {
		if strings.Contains(q, "mutation") || secretFields.MatchString(q) {
			t.Errorf("query asks for something it must not:\n%s", q)
		}
	}
	kinds := map[string]string{}
	for _, b := range res.Files[0].Blocks {
		kinds[b.Label] = b.Kind
	}
	for label, kind := range map[string]string{
		"railway:workspace/" + ws:                            "account",
		"railway:project/" + project:                         "project",
		"railway:project/" + project + "/service/svc-api":    "service",
		"railway:project/" + project + "/service/svc-pg":     "database",
		"railway:project/" + project + "/service/svc-redis":  "cache",
		"railway:project/" + project + "/service/svc-worker": "service",
		"railway:project/" + project + "/bucket/bkt-1":       "bucket",
	} {
		if kinds[label] != kind {
			t.Errorf("%s: kind %q, want %q", label, kinds[label], kind)
		}
	}
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(res)
	for _, want := range []string{`"api.demo.example"`, `"github.com/demo/store-api"`, `"crashed"`, `"production"`, `"postgres"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("response lacks %s", want)
		}
	}
}

func TestEnvironmentAndWorkspaceChoice(t *testing.T) {
	res, err := collect(t, &fakeAPI{}, map[string]string{railway.ConfigEnvironment: "preview"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], `"preview"`) {
		t.Errorf("missing environment should warn: %v", res.Warnings)
	}
	if _, err := collect(t, &fakeAPI{other: true}, map[string]string{}); err == nil || !strings.Contains(err.Error(), railway.ConfigWorkspace) {
		t.Errorf("several workspaces should ask for workspace_id: %v", err)
	}
	res, err = collect(t, &fakeAPI{other: true}, map[string]string{railway.ConfigWorkspace: ws})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range res.Files[0].Blocks {
		if strings.Contains(b.Label, "prj-9") {
			t.Error("a project of another workspace was included")
		}
	}
}

func TestWorkspaceToken(t *testing.T) {
	res, err := collect(t, &fakeAPI{wsToken: true}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Account != ws {
		t.Errorf("account %q", res.Account)
	}
}

func TestSyncAndValidate(t *testing.T) {
	res, err := collect(t, &fakeAPI{}, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	res.Protocol = plugin.ProtocolVersion
	out, _ := json.Marshal(res)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, pluginrun.Prefix+railway.Name), []byte("#!/bin/sh\ncat <<'EOF'\n"+string(out)+"\nEOF\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(pluginrun.PathEnv, bin)
	dir := t.TempDir()
	conf := "source \"railway\" \"apps\" {}\n\nservice \"api\" {\n  id    = \"railway:project/" + project + "/service/svc-api\"\n  title = \"Store API (Railway)\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "map.iw.hcl"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	v, err := syncer.Sync(context.Background(), dir, syncer.Options{}, &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if len(v.Diags) > 0 {
		var b bytes.Buffer
		_ = validate.WriteText(&b, v, 100, false)
		t.Fatalf("map has diagnostics:\n%s", b.String())
	}
	if c := v.Model.Count(); c.Merged != 1 || c.Nodes != 7 {
		t.Errorf("counts %+v", c)
	}
}
