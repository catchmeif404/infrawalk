package pluginrun_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/catchmeif404/infrawalk/internal/syncer"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

// fakePlugin writes a shell script plugin that prints describe and collect
// output, and puts its directory in INFRAWALK_PLUGIN_PATH.
func fakePlugin(t *testing.T, sourceType, collectJSON string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"describe) echo '{\"protocol\":1,\"name\":\"" + sourceType + "\",\"version\":\"0.0.1\",\"description\":\"fake\",\"token_env\":\"FAKE_TOKEN\"}' ;;\n" +
		"collect) cat > \"" + filepath.Join(dir, "request.json") + "\"; echo 'reading fake' >&2; cat <<'EOF'\n" + collectJSON + "\nEOF\n ;;\n" +
		"*) echo 'usage' >&2; exit 2 ;;\n" +
		"esac\n"
	path := filepath.Join(dir, pluginrun.Prefix+sourceType)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(pluginrun.PathEnv, dir)
}

const goodResponse = `{"protocol":1,"account":"0123abcd","files":[{"scope":"global","blocks":[
 {"kind":"account","label":"0123abcd","attrs":[{"name":"provider","type":"string","string":"fake"},{"name":"title","type":"string","string":"Fake account"}]},
 {"kind":"function","label":"api","attrs":[{"name":"account","type":"string","string":"0123abcd"},{"name":"platform","type":"string","string":"fake-functions"},{"name":"routes","type":"list","list":["api.demo.example/*"]},{"name":"secrets","type":"list","list":["PAYMENT_KEY"]}]},
 {"kind":"database","label":"db-1","attrs":[{"name":"account","type":"string","string":"0123abcd"},{"name":"platform","type":"string","string":"fake-sql"}]},
 {"kind":"connection","label":"binding/api->db-1","attrs":[{"name":"from","type":"string","string":"api"},{"name":"to","type":"string","string":"db-1"},{"name":"kind","type":"string","string":"sql"},{"name":"via","type":"string","string":"binding"}]}
]}],"warnings":["queues: not enabled on this account"]}`

func TestDescribeAndInstalled(t *testing.T) {
	fakePlugin(t, "fake", goodResponse)
	path, err := pluginrun.Find("fake")
	if err != nil {
		t.Fatal(err)
	}
	d, err := pluginrun.Describe(context.Background(), path)
	if err != nil || d.Name != "fake" || d.TokenEnv != "FAKE_TOKEN" {
		t.Fatalf("describe: %+v %v", d, err)
	}
	if pluginrun.Installed()["fake"] != path {
		t.Errorf("Installed does not list the plugin: %v", pluginrun.Installed())
	}
	if _, err := pluginrun.Find("nothing-here"); !errors.Is(err, pluginrun.ErrNotFound) {
		t.Errorf("missing plugin: %v", err)
	}
}

func TestCollect(t *testing.T) {
	fakePlugin(t, "fake", goodResponse)
	var log bytes.Buffer
	res, err := pluginrun.Collect(context.Background(), pluginrun.Source{Type: "fake", Name: "edge", TokenEnv: "MY_TOKEN", Config: map[string]string{"zone": "demo.example"}}, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Account != "0123abcd" || len(res.Files) != 1 || res.Files[0].Name() != "fake.0123abcd.global.iw.hcl" || len(res.Warnings) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(log.String(), "reading fake") {
		t.Error("plugin stderr did not reach the log")
	}
	req, _ := os.ReadFile(filepath.Join(os.Getenv(pluginrun.PathEnv), "request.json"))
	for _, want := range []string{`"token_env":"MY_TOKEN"`, `"zone":"demo.example"`, `"name":"edge"`} {
		if !strings.Contains(string(req), want) {
			t.Errorf("request lacks %s: %s", want, req)
		}
	}
	if strings.Contains(string(req), "secret") {
		t.Error("request carries something it should not")
	}
}

func TestCollectRejectsBadOutput(t *testing.T) {
	cases := map[string]string{
		"annotation kind": `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"note","label":"n","attrs":[]}]}]}`,
		"unknown kind":    `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"lambda","label":"n","attrs":[]}]}]}`,
		"unknown attr":    `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"kv","label":"n","attrs":[{"name":"password","type":"string","string":"x"}]}]}]}`,
		"aws_id":          `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"kv","label":"n","attrs":[{"name":"aws_id","type":"string","string":"x"}]}]}]}`,
		"wrong type":      `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"kv","label":"n","attrs":[{"name":"title","type":"bool","bool":true}]}]}]}`,
		"bad scope":       `{"protocol":1,"account":"a","files":[{"scope":"../x","blocks":[]}]}`,
		"bad account":     `{"protocol":1,"account":"a/b","files":[]}`,
		"no account":      `{"protocol":1,"account":"","files":[]}`,
		"duplicate":       `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"kv","label":"n","attrs":[]},{"kind":"kv","label":"n","attrs":[]}]}]}`,
		"protocol":        `{"protocol":2,"account":"a","files":[]}`,
		"not json":        `hello`,
	}
	for name, out := range cases {
		t.Run(name, func(t *testing.T) {
			fakePlugin(t, "fake", out)
			if _, err := pluginrun.Collect(context.Background(), pluginrun.Source{Type: "fake", Name: "x"}, &bytes.Buffer{}); err == nil {
				t.Fatal("bad output accepted")
			}
		})
	}
}

// TestSyncWithPlugin runs a whole sync through a plugin and validates the map.
func TestSyncWithPlugin(t *testing.T) {
	fakePlugin(t, "fake", goodResponse)
	dir := t.TempDir()
	conf := `source "fake" "edge" {
  token_env = "MY_TOKEN"
}

function "api" {
  aws_id = "api"
  title  = "Edge API"
}
`
	if err := os.WriteFile(filepath.Join(dir, "map.iw.hcl"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	// A stale file of the same plugin account goes; an AWS file stays.
	obs := filepath.Join(dir, "observed")
	_ = os.MkdirAll(obs, 0o755)
	stale := filepath.Join(obs, "fake.0123abcd.old.iw.hcl")
	aws := filepath.Join(obs, "0123abcd.global.iw.hcl")
	for _, p := range []string{stale, aws} {
		if err := os.WriteFile(p, []byte(observed.Header+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	res, err := syncer.Sync(context.Background(), dir, syncer.Options{}, &log)
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if res.Diags.HasErrors() {
		var buf bytes.Buffer
		_ = validate.WriteText(&buf, res, 100, false)
		t.Fatalf("map does not validate after a plugin sync:\n%s", buf.String())
	}
	if c := res.Model.Count(); c.Merged != 1 || c.Edges != 1 {
		t.Errorf("counts %+v", c)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale plugin file not removed")
	}
	if _, err := os.Stat(aws); err != nil {
		t.Error("AWS file of a same-looking account was removed")
	}
}

func TestSyncRefusesSecretFromPlugin(t *testing.T) {
	leak := `{"protocol":1,"account":"a","files":[{"scope":"global","blocks":[{"kind":"function","label":"f","attrs":[{"name":"url","type":"string","string":"https://x.example/?X-Amz-Signature=abc"}]}]}]}`
	fakePlugin(t, "fake", leak)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.iw.hcl"), []byte("source \"fake\" \"x\" {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := syncer.Sync(context.Background(), dir, syncer.Options{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatalf("secret from a plugin was not refused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "observed")); !os.IsNotExist(err) {
		t.Error("something was written")
	}
}
