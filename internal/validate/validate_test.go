package validate

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// Run `go test ./internal/validate -update` to rewrite expected.txt files.
var update = flag.Bool("update", false, "rewrite golden files")

const (
	casesDir   = "testdata/cases"
	goldenFile = "expected.txt"
	goldenWide = 80
)

// TestGolden runs validate on each testdata/cases/<name> directory and
// compares the text output with its expected.txt.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(casesDir, e.Name())
		t.Run(e.Name(), func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteText(&buf, Run(dir), goldenWide, false); err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join(dir, goldenFile)
			if *update {
				if err := os.WriteFile(golden, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if got := buf.String(); got != string(want) {
				t.Errorf("output differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
			}
		})
	}
}

// TestDemoExample keeps the shipped example valid. Its only warning is the
// incomplete Cloudflare sync it shows on purpose.
func TestDemoExample(t *testing.T) {
	res := Run(filepath.Join("..", "..", "examples", "demo"))
	if len(res.Diags) != 1 || res.Diags[0].Summary != "Incomplete sync" || len(res.Model.Gaps) != 1 {
		var buf bytes.Buffer
		_ = WriteText(&buf, res, goldenWide, false)
		t.Fatalf("demo example has diagnostics:\n%s", buf.String())
	}
	c := res.Model.Count()
	if c.Merged == 0 || c.Observed == 0 || c.Declared == 0 {
		t.Fatalf("demo example should cover merged, observed-only and hand-written nodes; got %+v", c)
	}
	// Its work space (the old target) is valid too.
	spaces, _ := filepath.Glob(filepath.Join("..", "..", "examples", "demo", "spaces", "*"))
	if len(spaces) == 0 {
		t.Fatal("demo example has no work space")
	}
	for _, dir := range spaces {
		if sres := Run(dir); sres.Diags.HasErrors() || len(sres.Model.Nodes) == 0 {
			t.Errorf("demo space %s: %v", filepath.Base(dir), sres.Diags)
		}
	}
}

// TestSecretNotEchoed makes sure a secret's diagnostic carries no source
// snippet, so CI logs never repeat the value.
func TestSecretNotEchoed(t *testing.T) {
	dir := filepath.Join(casesDir, "secret-value")
	var buf bytes.Buffer
	if err := WriteText(&buf, Run(dir), goldenWide, false); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("X-Amz-Signature")) {
		t.Fatalf("secret value echoed in output:\n%s", buf.String())
	}
}

func TestJSON(t *testing.T) {
	dir := filepath.Join(casesDir, "unknown-reference")
	var buf bytes.Buffer
	if err := WriteJSON(&buf, Run(dir), dir); err != nil {
		t.Fatal(err)
	}
	var out jsonOut
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Valid || out.ErrorCount != 1 || len(out.Diagnostics) != 1 {
		t.Fatalf("unexpected JSON: %s", buf.String())
	}
	d := out.Diagnostics[0]
	if d.Range == nil || d.Range.Filename != "a.iw" || d.Range.Start.Line != 3 {
		t.Fatalf("unexpected range: %+v", d.Range)
	}
}
