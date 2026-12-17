package railway

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ConfigAuth chooses where the token comes from: "token" (default, the
// environment variable) or "railway-cli", the login of the Railway CLI on this
// machine. A CLI login can write; the plugin still only sends queries.
const ConfigAuth = "auth"

// AuthCLI is the ConfigAuth value that borrows the Railway CLI login.
const AuthCLI = "railway-cli"

type cliConfig struct {
	User struct {
		Token          string `json:"token"`
		AccessToken    string `json:"accessToken"`
		TokenExpiresAt int64  `json:"tokenExpiresAt"`
	} `json:"user"`
}

// CheckCLILogin checks the saved login without returning its credentials.
func CheckCLILogin() error {
	_, err := cliLogin(time.Now())
	return err
}

// cliLogin reads the token of `railway login`. It never prints it.
func cliLogin(now time.Time) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(home, ".railway", "config.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("no Railway CLI login found (%s); run `railway login`, or use a token", path)
	}
	var c cliConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return "", fmt.Errorf("%s is not readable: %w", path, err)
	}
	if c.User.AccessToken != "" {
		if exp := c.User.TokenExpiresAt; exp > 0 && now.Unix() > exp {
			return "", fmt.Errorf("the Railway CLI login expired at %s; run `railway whoami` to refresh it",
				time.Unix(exp, 0).UTC().Format(time.RFC3339))
		}
		return c.User.AccessToken, nil
	}
	if c.User.Token != "" {
		return c.User.Token, nil
	}
	return "", fmt.Errorf("the Railway CLI is not logged in; run `railway login`")
}
