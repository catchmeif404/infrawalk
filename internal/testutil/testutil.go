// Package testutil holds helpers that several packages' tests share.
package testutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// repoRoot is the repository root, found from this file's place.
func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// Demo copies examples/demo into a temporary directory, without its work
// spaces, and adds the target the demo had before targets became work spaces
// (testdata/target), so tests of targets keep a fixture.
func Demo(t testing.TB) string {
	t.Helper()
	src := filepath.Join(repoRoot(), "examples", "demo")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "spaces" || strings.HasPrefix(rel, "spaces"+string(filepath.Separator)) {
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(repoRoot(), "testdata", "target", "targets.iw"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "targets.iw"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}
