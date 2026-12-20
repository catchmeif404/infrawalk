package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const inferMap = `
account "acct" {
  id = "111122223333"
}
vpc "v" {
  account = account.acct
}
cluster "c" {
  vpc = vpc.v
}
service "api" {
  id      = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api"
  title   = "Demo API"
  cluster = cluster.c
}
bucket "assets" {
  id      = "arn:aws:s3:::demo-assets-111122223333"
  account = account.acct
}
`

func runInfer(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newInferCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func inferFixture(t *testing.T) (dir, cfg string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.iw"), []byte(inferMap), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg = filepath.Join(t.TempDir(), "application.yml")
	body := "s3:\n  bucket: demo-assets-111122223333\nspring:\n  datasource:\n    password: topsecret-value\n"
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, cfg
}

func TestInferFormats(t *testing.T) {
	dir, cfg := inferFixture(t)
	before, _ := os.ReadDir(dir)
	sel := "--config=service.api=" + cfg
	for format, want := range map[string]string{
		"text": "DEFINITE", "json": `"status": "definite"`, "hcl": `to   = bucket.assets`,
	} {
		out, err := runInfer(t, dir, sel, "--format", format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s output lacks %q:\n%s", format, want, out)
		}
		for _, bad := range []string{"topsecret-value", cfg, "password"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s output leaks %q", format, bad)
			}
		}
	}
	after, _ := os.ReadDir(dir)
	if len(before) != len(after) {
		t.Error("infer must not write to the map directory")
	}
}

func TestInferErrors(t *testing.T) {
	dir, cfg := inferFixture(t)
	for name, args := range map[string][]string{
		"no config":  {dir},
		"bad format": {dir, "--config=service.api=" + cfg, "--format", "xml"},
		"bad spec":   {dir, "--config=nothing"},
		"unknown":    {dir, "--config=service.nope=" + cfg},
	} {
		out, err := runInfer(t, args...)
		if err == nil {
			t.Errorf("%s: expected error", name)
		}
		if strings.Contains(out+errString(err), cfg) {
			t.Errorf("%s: error echoes the config path", name)
		}
	}
	// An invalid map is refused.
	bad := t.TempDir()
	_ = os.WriteFile(filepath.Join(bad, "map.iw"), []byte(`service "x" { cluster = cluster.none }`), 0o600)
	if _, err := runInfer(t, bad, "--config=service.x="+cfg); err == nil {
		t.Error("invalid map must fail")
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestInferErrorsAreConstant(t *testing.T) {
	dir, cfg := inferFixture(t)
	secretMap := t.TempDir()
	_ = os.WriteFile(filepath.Join(secretMap, "map.iw"), []byte(inferMap+"\nservice \"leak\" {\n  cluster = cluster.c\n  title = \"AKIAIOSFODNN7EXAMPLE\"\n}\n"), 0o600)
	for name, args := range map[string][]string{
		"format":  {dir, "--config=service.api=" + cfg, "--format", "xml-" + cfg},
		"missing": {filepath.Join(dir, "nope-dir"), "--config=service.api=" + cfg},
		"secret":  {secretMap, "--config=service.api=" + cfg},
	} {
		out, err := runInfer(t, args...)
		if err == nil {
			t.Errorf("%s: expected error", name)
			continue
		}
		all := out + err.Error()
		for _, bad := range []string{cfg, dir, secretMap, "AKIA"} {
			if strings.Contains(all, bad) {
				t.Errorf("%s: error echoes %q", name, bad)
			}
		}
	}
}
