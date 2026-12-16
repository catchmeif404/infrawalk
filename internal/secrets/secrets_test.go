package secrets

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	// Test strings are built at run time so the source file itself does not
	// look like it holds credentials to secret scanners.
	akid := "AKIA" + "ABCDEFGHIJKLMNOP"
	secret := "wJalrXUtnFEMI/K7MDENG/bPxRfiCY" + "EXAMPLEKEY" // AWS documentation example key. gitleaks:allow
	cases := []struct {
		name string
		in   string
		hit  bool
	}{
		{"plain name", "demo/api/db-password", false},
		{"arn", "arn:aws:ecs:ap-northeast-2:111122223333:service/core/api", false},
		{"key id prefix only", "AKIAABCD", false},
		{"long lowercase path", "assets/images/thumbnails/large/productsx", false},
		{"full key id", "key " + akid, true},
		{"secret key", "secret=" + secret, true},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----", true},
		{"github token", "ghp_" + "abcdefghijklmnopqrstuvwxyz0123", true},
		{"slack token", "xoxb-" + "1234567890-abcdef", true},
		{"supabase access token", "sbp_" + strings.Repeat("a1", 20), true},
		{"supabase secret key", "sb_secret_" + "abcdefghijklmnopqrstuv", true},
		{"supabase publishable key name", "sb_publishable_ is fine to name", false},
		{"jwt", "eyJ" + "hbGciOiJIUzI1.eyJzdWIiOiIxMjM0.SflKxwRJSMeKKF2QT4fwpM", true},
		{"presigned url", "https://b.s3.amazonaws.com/k?X-Amz-Signature=abc", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := len(Find(c.in)) > 0
			if got != c.hit {
				t.Fatalf("Find(%q) hit=%v, want %v", c.in, got, c.hit)
			}
		})
	}
}
