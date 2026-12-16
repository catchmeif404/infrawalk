package cloudflare

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWranglerLogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if _, err := wranglerLogin(now); err == nil || !strings.Contains(err.Error(), "wrangler login") {
		t.Fatalf("no login: %v", err)
	}
	dir := filepath.Join(home, ".config", ".wrangler", "config")
	_ = os.MkdirAll(dir, 0o700)
	write := func(exp string) {
		cfg := "oauth_token = \"fake-oauth-token\"\nexpiration_time = \"" + exp + "\"\nrefresh_token = \"fake-refresh\"\n"
		if err := os.WriteFile(filepath.Join(dir, "default.toml"), []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("2026-12-16T13:00:00.000Z")
	if tok, err := wranglerLogin(now); err != nil || tok != "fake-oauth-token" {
		t.Fatalf("valid login: %q %v", tok, err)
	}
	write("2026-12-16T11:00:00.000Z")
	if _, err := wranglerLogin(now); err == nil || !strings.Contains(err.Error(), "wrangler whoami") {
		t.Fatalf("expired login: %v", err)
	}
}
