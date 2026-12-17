package observed_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

func TestSyncMigratesLegacySnapshotsForSelectedAccount(t *testing.T) {
	dir := t.TempDir()
	obsDir := filepath.Join(dir, "observed")
	if err := os.Mkdir(obsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, contents []byte) {
		t.Helper()
		if err := os.WriteFile(path, contents, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := observed.File{Provider: "railway", Account: "demo", Scope: "global", Blocks: []observed.Block{
		{Kind: lang.KindAccount, Label: "demo"},
	}}
	other := observed.File{Provider: "railway", Account: "other", Scope: "global", Blocks: []observed.Block{
		{Kind: lang.KindAccount, Label: "other"},
	}}
	human := filepath.Join(dir, "map.iw.hcl")
	legacy := filepath.Join(obsDir, "railway.demo.global.iw.hcl")
	untouched := filepath.Join(obsDir, "railway.other.global.iw.hcl")
	write(human, []byte("infrawalk {}\n"))
	write(legacy, observed.Render(f))
	write(untouched, observed.Render(other))
	write(filepath.Join(obsDir, f.Name()), observed.Render(f))

	// A legacy snapshot alongside its replacement must not duplicate resources.
	if v := validate.Run(dir); v.Diags.HasErrors() || len(v.Model.Nodes) != 2 {
		t.Fatalf("mixed extensions: %s, %d resources", v.Diags, len(v.Model.Nodes))
	}
	if err := observed.Write(obsDir, []observed.File{f}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("obsolete generated file still present or inaccessible: %v", err)
	}
	for _, path := range []string{human, untouched, filepath.Join(obsDir, "railway.demo.global.iw")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
