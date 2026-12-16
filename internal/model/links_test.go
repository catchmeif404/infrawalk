package model_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestHostLinks connects Cloudflare DNS records to a Railway service by host
// name, both by record name and by CNAME target, without duplicates.
func TestHostLinks(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "map.iw.hcl"), "external \"x\" {}\n")
	write(t, filepath.Join(dir, "observed", "cloudflare.acct.global.iw.hcl"), `
account "acct" {
  provider = "cloudflare"
}
dns_record "cf:api" {
  account = "acct"
  record  = "api.demo.example"
  type    = "CNAME"
  value   = "api-demo.up.railway.app."
}
dns_record "cf:search" {
  account = "acct"
  record  = "search.demo.example"
  type    = "CNAME"
  value   = "search-demo.up.railway.app"
}
dns_record "cf:mail" {
  account = "acct"
  record  = "mail.demo.example"
  type    = "A"
  value   = "203.0.113.25"
}
`)
	write(t, filepath.Join(dir, "observed", "railway.ws.global.iw.hcl"), `
account "rw:ws" {
  provider = "railway"
}
project "rw:p" {
  account = "rw:ws"
}
service "rw:api" {
  project = "rw:p"
  routes  = ["api.demo.example", "api-demo.up.railway.app"]
}
service "rw:search" {
  project = "rw:p"
  routes  = ["search-demo.up.railway.app"]
}
service "rw:wild" {
  project = "rw:p"
  routes  = ["*.demo.example"]
}
`)
	cfg, diags := lang.Load(dir)
	if diags.HasErrors() {
		t.Fatal(diags.Error())
	}
	m, diags := model.Build(cfg)
	if diags.HasErrors() {
		t.Fatal(diags.Error())
	}
	got := map[string]bool{}
	for _, e := range m.Edges {
		if e.Via == model.LinkVia {
			got[string(e.From)+" -> "+string(e.To)] = true
		}
	}
	want := []string{
		`dns_record["cf:api"] -> service["rw:api"]`,
		`dns_record["cf:search"] -> service["rw:search"]`,
	}
	if len(got) != len(want) {
		t.Errorf("got %d links %v, want %v", len(got), got, want)
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("missing link %s", w)
		}
	}
}
