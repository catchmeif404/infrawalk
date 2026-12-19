package cloudflare_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/catchmeif404/infrawalk/internal/syncer"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/catchmeif404/infrawalk/plugins/cloudflare"
)

// Fake account data only.
const (
	acct   = "0123456789abcdef0123456789abcdef"
	zoneID = "zone0000000000000000000000000001"
	d1ID   = "4b1e0000-0000-4000-8000-000000000001"
	kvID   = "kv000000000000000000000000000001"
)

func ok(result any, extra ...string) string {
	b, _ := json.Marshal(result)
	info := `"result_info":{"page":1,"total_pages":1}`
	if len(extra) > 0 {
		info = extra[0]
	}
	return `{"success":true,"errors":[],"result":` + string(b) + `,` + info + `}`
}

type fakeAPI struct {
	mu      sync.Mutex
	methods []string
	paths   []string
}

func (f *fakeAPI) handler() http.Handler {
	routes := map[string]string{
		"/accounts": ok([]map[string]string{{"id": acct, "name": "Demo"}}),
		"/zones":    ok([]map[string]string{{"id": zoneID, "name": "demo.example", "status": "active"}}),
		"/zones/" + zoneID + "/dns_records": ok([]map[string]any{
			{"id": "rec1", "type": "CNAME", "name": "api.demo.example", "content": "demo-api.workers.dev", "proxied": true},
			{"id": "rec2", "type": "A", "name": "mail.demo.example", "content": "203.0.113.25", "proxied": false},
			{"id": "rec3", "type": "TXT", "name": "demo.example", "content": "verification=kept-out"},
			{"id": "rec4", "type": "CNAME", "name": "www.demo.example", "content": "demo-site.pages.dev", "proxied": true},
			{"id": "rec5", "type": "A", "name": "origin.demo.example", "content": "203.0.113.50", "proxied": true},
		}),
		"/zones/" + zoneID + "/workers/routes":         ok([]map[string]string{{"pattern": "api.demo.example/*", "script": "demo-api"}}),
		"/accounts/" + acct + "/d1/database":           ok([]map[string]string{{"uuid": d1ID, "name": "demo-orders"}}),
		"/accounts/" + acct + "/r2/buckets":            ok(map[string]any{"buckets": []map[string]string{{"name": "demo-assets", "location": "apac"}}}, `"result_info":{"cursor":""}`),
		"/accounts/" + acct + "/storage/kv/namespaces": ok([]map[string]string{{"id": kvID, "title": "demo-sessions"}}),
		"/accounts/" + acct + "/workers/scripts":       ok([]map[string]string{{"id": "demo-api"}, {"id": "demo-mailer"}}),
		"/accounts/" + acct + "/workers/domains":       ok([]map[string]string{}),
		"/accounts/" + acct + "/workers/scripts/demo-api/settings": ok(map[string]any{"bindings": []map[string]string{
			{"type": "d1", "name": "DB", "database_id": d1ID},
			{"type": "r2_bucket", "name": "ASSETS", "bucket_name": "demo-assets"},
			{"type": "kv_namespace", "name": "SESSIONS", "namespace_id": kvID},
			{"type": "service", "name": "MAILER", "service": "demo-mailer"},
			{"type": "secret_text", "name": "PAYMENT_KEY"},
			{"type": "plain_text", "name": "MODE", "text": "plain-value-that-must-not-leak"},
		}}),
		"/accounts/" + acct + "/workers/scripts/demo-mailer/settings": ok(map[string]any{"bindings": []map[string]string{}}),
		"/accounts/" + acct + "/pages/projects": ok([]map[string]any{{"name": "demo-site", "subdomain": "demo-site.pages.dev", "domains": []string{"www.demo.example"},
			"deployment_configs": map[string]any{
				"production": map[string]any{
					"env_vars": map[string]any{
						"PUBLIC_API_URL": map[string]string{"type": "plain_text", "value": "https://api.demo.example/private-path?key=private-value"},
						"OTHER_API":      map[string]string{"type": "secret_text", "value": "https://secret.demo.example"},
					},
					"r2_buckets": map[string]any{"IMAGES": map[string]string{"name": "demo-assets"}},
				},
				"preview": map[string]any{"env_vars": map[string]any{"PREVIEW_API": map[string]string{"type": "plain_text", "value": "https://preview.demo.example"}}},
			},
		}}),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.methods = append(f.methods, r.Method)
		f.paths = append(f.paths, r.URL.Path)
		f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"bad token"}],"result":null}`))
			return
		}
		if r.URL.Path == "/accounts/"+acct+"/pages/projects" && r.URL.Query().Get("per_page") != "10" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"Invalid list options provided"}],"result":null}`))
			return
		}
		if r.URL.Path == "/accounts/"+acct+"/queues" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"Authentication error"}],"result":null}`))
			return
		}
		body, found := routes[r.URL.Path]
		if !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"not found"}],"result":null}`))
			return
		}
		_, _ = w.Write([]byte(body))
	})
}

func collect(t *testing.T) (plugin.CollectResponse, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("TEST_CF_TOKEN", "test-token")
	p := cloudflare.Plugin{BaseURL: srv.URL, Version: "test"}
	res, err := p.Collect(context.Background(), plugin.Source{Name: "edge", TokenEnv: "TEST_CF_TOKEN", Config: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	return res, api
}

func TestCollect(t *testing.T) {
	res, api := collect(t)
	for _, m := range api.methods {
		if m != http.MethodGet {
			t.Fatalf("sent a %s request", m)
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep "->" readable in the checks below
	_ = enc.Encode(res)
	text := buf.String()
	for _, want := range []string{
		`"provider"`, `cloudflare:` + acct + `:worker/demo-api`, `cloudflare:` + acct + `:d1/` + d1ID,
		`cloudflare:` + acct + `:r2/demo-assets`, `"PAYMENT_KEY"`, `"api.demo.example/*"`,
		`binding/demo-api->DB`, `binding/demo-api->demo-mailer`, `route/api.demo.example->demo-api`,
		`cloudflare:` + acct + `:pages/demo-site`, `"proxied by Cloudflare"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("response lacks %s", want)
		}
	}
	for _, never := range []string{"plain-value-that-must-not-leak", "verification=kept-out", "PUBLIC_API_URL", "private-path", "private-value", "secret.demo.example", "preview.demo.example", "MODE", "test-token", "203.0.113.50"} {
		if strings.Contains(text, never) {
			t.Errorf("response contains %q", never)
		}
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Queues") {
		t.Errorf("want one Queues warning, got %v", res.Warnings)
	}
}

func TestMissingToken(t *testing.T) {
	p := cloudflare.Plugin{BaseURL: "http://127.0.0.1:1"}
	if _, err := p.Collect(context.Background(), plugin.Source{TokenEnv: "TEST_CF_TOKEN_UNSET"}); err == nil || !strings.Contains(err.Error(), "TEST_CF_TOKEN_UNSET") {
		t.Fatalf("missing token: %v", err)
	}
}

// TestSyncAndValidate feeds the plugin's real output through infrawalk's
// plugin runner and sync, and checks the map validates.
func TestSyncAndValidate(t *testing.T) {
	res, _ := collect(t)
	res.Protocol = plugin.ProtocolVersion
	out, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\ncat <<'EOF'\n" + string(out) + "\nEOF\n"
	if err := os.WriteFile(filepath.Join(bin, pluginrun.Prefix+cloudflare.Name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(pluginrun.PathEnv, bin)

	dir := t.TempDir()
	conf := `source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"
}

function "api" {
  id = "cloudflare:` + acct + `:worker/demo-api"
  title  = "Edge API"
}
`
	if err := os.WriteFile(filepath.Join(dir, "map.iw"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	v, err := syncer.Sync(context.Background(), dir, syncer.Options{}, &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	// The fake denies one product: the map validates, with one warning that
	// the sync was incomplete, and the gap is on the model for the viewer.
	if len(v.Diags) != 1 || v.Diags[0].Summary != "Incomplete sync" {
		var buf bytes.Buffer
		_ = validate.WriteText(&buf, v, 100, false)
		t.Fatalf("want only the incomplete-sync warning:\n%s", buf.String())
	}
	if len(v.Model.Gaps) != 1 || !v.Model.Gaps[0].HasAccount || !strings.Contains(strings.Join(v.Model.Gaps[0].Skipped, ";"), "Queues") {
		t.Errorf("gaps %+v", v.Model.Gaps)
	}
	var website, apiLink, storage bool
	for _, n := range v.Model.Nodes {
		if n.Kind == "website" && n.Attrs["platform"].Str == "cloudflare-pages" && len(n.Attrs["endpoint_hashes"].List) == 1 {
			website = true
		}
	}
	for _, e := range v.Model.Edges {
		if !strings.HasPrefix(string(e.From), "website[") {
			continue
		}
		if e.Kind == "http" && e.To == "function.api" && e.Via == "env" {
			apiLink = true
		}
		if e.Kind == "storage" && e.Via == "binding" {
			storage = true
		}
	}
	if !website || !apiLink || !storage {
		t.Fatalf("website=%t apiLink=%t storage=%t", website, apiLink, storage)
	}
	if c := v.Model.Count(); c.Merged != 1 || c.Edges < 5 {
		t.Errorf("counts %+v", c)
	}
}
