package railway

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCLILogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	now := time.Unix(1_800_000_000, 0)
	if _, err := cliLogin(now); err == nil || !strings.Contains(err.Error(), "railway login") {
		t.Fatalf("no login: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(home, ".railway"), 0o700)
	write := func(exp int64) {
		cfg := `{"user":{"accessToken":"fake-access","refreshToken":"fake-refresh","token":null,"tokenExpiresAt":` + strconv.FormatInt(exp, 10) + `}}`
		if err := os.WriteFile(filepath.Join(home, ".railway", "config.json"), []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(now.Unix() + 600)
	if tok, err := cliLogin(now); err != nil || tok != "fake-access" {
		t.Fatalf("valid login: %q %v", tok, err)
	}
	write(now.Unix() - 1)
	if _, err := cliLogin(now); err == nil || !strings.Contains(err.Error(), "railway whoami") {
		t.Fatalf("expired login: %v", err)
	}
}
