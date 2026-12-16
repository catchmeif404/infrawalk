package plan

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func load(t *testing.T, dir string) validate.Result {
	t.Helper()
	res := validate.Run(dir)
	if res.Diags.HasErrors() {
		var buf bytes.Buffer
		_ = validate.WriteText(&buf, res, 100, false)
		t.Fatalf("%s does not validate:\n%s", dir, buf.String())
	}
	return res
}

func TestWritten(t *testing.T) {
	res := load(t, filepath.Join("testdata", "written"))
	p := Written(res.Config, res.Model)
	c := p.Counts()
	if c[ActionMissing] != 1 || c[ActionBroken] != 3 || !p.HasChanges() {
		t.Fatalf("want 1 missing and 3 broken, got %v", c)
	}
	var buf bytes.Buffer
	if err := WriteText(&buf, p, true); err != nil {
		t.Fatal(err)
	}
	golden(t, "written.txt", buf.Bytes())
}

func TestDrift(t *testing.T) {
	res := load(t, filepath.Join("testdata", "drift"))
	fresh, diags := lang.LoadObserved(filepath.Join("testdata", "drift-fresh"))
	if diags.HasErrors() {
		t.Fatal(diags.Error())
	}
	p := Written(res.Config, res.Model)
	p.Refreshed = true
	p.Drift = Drift(res.Config, fresh, res.Model)
	c := p.Counts()
	if c[ActionAdd] != 1 || c[ActionRemove] != 1 || c[ActionChange] != 2 {
		t.Fatalf("want 1 added, 1 removed, 2 changed; got %v", c)
	}
	var buf bytes.Buffer
	if err := WriteText(&buf, p, false); err != nil {
		t.Fatal(err)
	}
	golden(t, "drift.txt", buf.Bytes())

	buf.Reset()
	if err := WriteJSON(&buf, p); err != nil {
		t.Fatal(err)
	}
	var back Plan
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil || len(back.Drift) != 4 {
		t.Fatalf("JSON round trip: %v, %d drift entries", err, len(back.Drift))
	}
}

func TestNoChangesOnDemo(t *testing.T) {
	res := load(t, filepath.Join("..", "..", "examples", "demo"))
	if p := Written(res.Config, res.Model); p.HasChanges() {
		t.Fatalf("demo should have no plan changes, got %+v", p.Written)
	}
}

func TestNothingSynced(t *testing.T) {
	res := load(t, filepath.Join("..", "validate", "testdata", "cases", "target-ok"))
	p := Written(res.Config, res.Model)
	var buf bytes.Buffer
	_ = WriteText(&buf, p, false)
	if p.Synced || p.HasChanges() || !bytes.Contains(buf.Bytes(), []byte("Run `infrawalk sync` first")) {
		t.Fatalf("unexpected plan for an unsynced dir: %s", buf.String())
	}
}
