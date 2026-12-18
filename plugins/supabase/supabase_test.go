package supabase_test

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
	"github.com/catchmeif404/infrawalk/plugins/supabase"
)

// Fake organization and projects only.
const (
	org  = "demoorg"
	refA = "abcdefghijklmnopqrst"
	refB = "bcdefghijklmnopqrstu"
)

type fakeAPI struct {
	mu    sync.Mutex
	calls []string
	orgs  string
}

func (f *fakeAPI) handler() http.Handler {
	routes := map[string]string{
		"/v1/projects": `[
			{"id":"` + refA + `","ref":"` + refA + `","organization_id":"` + org + `","name":"demo-app","region":"ap-northeast-2","status":"ACTIVE_HEALTHY","database":{"version":"15.8.1"}},
			{"id":"` + refB + `","organization_id":"other","name":"someone-else","region":"us-east-1","status":"ACTIVE_HEALTHY"}]`,
		"/v1/projects/" + refA + "/functions": `[{"slug":"send-receipt","name":"send-receipt","status":"ACTIVE","verify_jwt":true}]`,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/v1/organizations":
			_, _ = w.Write([]byte(f.orgs))
		case r.URL.Path == "/v1/projects/"+refA+"/storage/buckets":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"missing permission storage_read"}`))
		default:
			body, ok := routes[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"not found"}`))
				return
			}
			_, _ = w.Write([]byte(body))
		}
	})
}

func collect(t *testing.T, orgs string, cfg map[string]string) (plugin.CollectResponse, *fakeAPI, error) {
	t.Helper()
	api := &fakeAPI{orgs: orgs}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("TEST_SB_TOKEN", "test-token")
	res, err := supabase.Plugin{BaseURL: srv.URL}.Collect(context.Background(), plugin.Source{TokenEnv: "TEST_SB_TOKEN", Config: cfg})
	return res, api, err
}

const oneOrg = `[{"id":"` + org + `","name":"Demo Org"}]`

func TestCollect(t *testing.T) {
	res, api, err := collect(t, oneOrg, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range api.calls {
		if !strings.HasPrefix(c, "GET ") || strings.Contains(c, "api-keys") || strings.Contains(c, "secrets") {
			t.Errorf("unexpected call %s", c)
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(res)
	text := buf.String()
	for _, want := range []string{`"supabase:org/demoorg"`, `"supabase:project/` + refA + `"`, `"supabase:project/` + refA + `/database"`,
		`"supabase:project/` + refA + `/function/send-receipt"`, `"15.8.1"`, `"Demo Org"`} {
		if !strings.Contains(text, want) {
			t.Errorf("response lacks %s", want)
		}
	}
	if strings.Contains(text, refB) {
		t.Error("a project of another organization was included")
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Storage") {
		t.Errorf("want one Storage warning, got %v", res.Warnings)
	}
}

func TestSeveralOrganizations(t *testing.T) {
	two := `[{"id":"` + org + `","name":"Demo Org"},{"id":"other","name":"Other"}]`
	if _, _, err := collect(t, two, map[string]string{}); err == nil || !strings.Contains(err.Error(), "organization_id") {
		t.Fatalf("want a hint to set organization_id, got %v", err)
	}
	if _, _, err := collect(t, two, map[string]string{supabase.ConfigOrganization: org}); err != nil {
		t.Fatal(err)
	}
}

func TestSyncAndValidate(t *testing.T) {
	res, _, err := collect(t, oneOrg, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	res.Protocol = plugin.ProtocolVersion
	out, _ := json.Marshal(res)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, pluginrun.Prefix+supabase.Name), []byte("#!/bin/sh\ncat <<'EOF'\n"+string(out)+"\nEOF\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(pluginrun.PathEnv, bin)
	dir := t.TempDir()
	conf := "source \"supabase\" \"data\" {}\n\nproject \"app\" {\n  id = \"supabase:project/" + refA + "\"\n  title  = \"Store backend\"\n}\n"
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
		var b bytes.Buffer
		_ = validate.WriteText(&b, v, 100, false)
		t.Fatalf("want only the incomplete-sync warning:\n%s", b.String())
	}
	if len(v.Model.Gaps) != 1 || !v.Model.Gaps[0].HasAccount || !strings.Contains(strings.Join(v.Model.Gaps[0].Skipped, ";"), "Storage buckets of demo-app") {
		t.Errorf("gaps %+v", v.Model.Gaps)
	}
	if c := v.Model.Count(); c.Merged != 1 || c.Nodes != 4 {
		t.Errorf("counts %+v", c)
	}
}
