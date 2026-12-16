package cloudflare

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// ConfigAuth chooses where the token comes from: "token" (default, the
// environment variable) or "wrangler", the login of the wrangler CLI on this
// machine. A wrangler login can write; the plugin still only sends GET.
const ConfigAuth = "auth"

// AuthWrangler is the ConfigAuth value that borrows the wrangler login.
const AuthWrangler = "wrangler"

var (
	wranglerToken  = regexp.MustCompile(`(?m)^\s*oauth_token\s*=\s*"([^"]+)"`)
	wranglerExpiry = regexp.MustCompile(`(?m)^\s*expiration_time\s*=\s*"([^"]+)"`)
)

// wranglerConfigPaths are where wrangler keeps its login, newest layout first.
func wranglerConfigPaths() []string {
	home, _ := os.UserHomeDir()
	var paths []string
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		paths = append(paths, filepath.Join(x, ".wrangler", "config", "default.toml"))
	}
	return append(paths,
		filepath.Join(home, "Library", "Preferences", ".wrangler", "config", "default.toml"),
		filepath.Join(home, ".config", ".wrangler", "config", "default.toml"),
		filepath.Join(home, ".wrangler", "config", "default.toml"),
	)
}

// wranglerLogin reads the OAuth token of `wrangler login`. It never prints it.
func wranglerLogin(now time.Time) (string, error) {
	for _, p := range wranglerConfigPaths() {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		tok := wranglerToken.FindSubmatch(b)
		if tok == nil {
			return "", fmt.Errorf("%s has no wrangler login; run `npx wrangler login`", p)
		}
		if exp := wranglerExpiry.FindSubmatch(b); exp != nil {
			if t, err := time.Parse(time.RFC3339, string(exp[1])); err == nil && now.After(t) {
				return "", fmt.Errorf("the wrangler login expired at %s; run `npx wrangler whoami` to refresh it", t.Format(time.RFC3339))
			}
		}
		return string(tok[1]), nil
	}
	return "", fmt.Errorf("no wrangler login found on this machine; run `npx wrangler login`, or use an API token")
}
