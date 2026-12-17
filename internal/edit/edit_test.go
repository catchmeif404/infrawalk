package edit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const base = `# Names for synced resources. This comment must survive edits.

system "store" {
  title = "Store"
  color = "#2F6BEB"
}

external "partner" {
  title = "Partner" # inline comment stays too
}
`

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "store.iw"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "observed"), 0o755); err != nil {
		t.Fatal(err)
	}
	obs := "bucket \"arn:aws:s3:::demo-assets\" {\n  title = \"demo-assets\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "observed", "111122223333.global.iw"), []byte(obs), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateKeepsComments(t *testing.T) {
	dir := setup(t)
	res, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"partner"}, Set: map[string]string{"url": `"https://partner.example"`}})
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(dir, "store.iw"))
	if res.Created || res.File != "store.iw" {
		t.Errorf("unexpected result %+v", res)
	}
	for _, want := range []string{"This comment must survive edits", "# inline comment stays too", `url   = "https://partner.example"`} {
		if !strings.Contains(got, want) {
			t.Errorf("file lacks %q:\n%s", want, got)
		}
	}
}

func TestCreateAnnotation(t *testing.T) {
	dir := setup(t)
	res, err := Apply(dir, Upsert{BlockType: "bucket", Labels: []string{"assets"}, Set: map[string]string{
		"system": "system.store", "title": `"Product images"`, "id": `"arn:aws:s3:::demo-assets"`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.File != DefaultFile {
		t.Errorf("unexpected result %+v", res)
	}
	got := read(t, filepath.Join(dir, DefaultFile))
	want := "bucket \"assets\" {\n  id     = \"arn:aws:s3:::demo-assets\"\n  title  = \"Product images\"\n  system = system.store\n}\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestLegacyEditAndNewFilename(t *testing.T) {
	dir := setup(t)
	legacy := filepath.Join(dir, "store.iw.hcl")
	if err := os.Rename(filepath.Join(dir, "store.iw"), legacy); err != nil {
		t.Fatal(err)
	}
	updated, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"partner"}, Set: map[string]string{"title": `"Updated"`}})
	if err != nil || updated.Created || updated.File != "store.iw.hcl" || !strings.Contains(read(t, legacy), `"Updated"`) {
		t.Fatalf("update legacy file: %+v, %v", updated, err)
	}
	created, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"new"}, File: "new.iw.hcl"})
	if err != nil || !created.Created || created.File != "new.iw" {
		t.Fatalf("create with legacy filename: %+v, %v", created, err)
	}
}

func TestRollbackOnNewError(t *testing.T) {
	dir := setup(t)
	before := read(t, filepath.Join(dir, "store.iw"))
	_, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"partner"}, Set: map[string]string{"system": "system.shop"}})
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), `No system named "shop"`) {
		t.Fatalf("want a rejected edit naming the unknown system, got %v", err)
	}
	if after := read(t, filepath.Join(dir, "store.iw")); after != before {
		t.Errorf("file changed after a rejected edit:\n%s", after)
	}
	// A rejected new block leaves no new file behind.
	_, err = Apply(dir, Upsert{BlockType: "subnet", Labels: []string{"lonely"}})
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("want rejection for a subnet without vpc, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, DefaultFile)); !os.IsNotExist(statErr) {
		t.Error("a rejected new block left its file behind")
	}
}

func TestRefusals(t *testing.T) {
	dir := setup(t)
	cases := []Upsert{
		{BlockType: "external", Labels: []string{"x"}, Set: map[string]string{"url": `"https://b.example/k?X-Amz-Signature=abc"`}},
		{BlockType: "external", Labels: []string{"x"}, Set: map[string]string{"title": `Product images`}},
		{BlockType: "external", Labels: []string{"x"}, File: "../escape.iw"},
		{BlockType: "external", Labels: []string{"x"}, File: "observed/x.iw"},
		{BlockType: "nonsense", Labels: []string{"x"}},
		{BlockType: "note", Labels: []string{"x"}, Target: "next"},
	}
	for _, c := range cases {
		if _, err := Apply(dir, c); err == nil {
			t.Errorf("Apply(%+v) should fail", c)
		}
	}
	if strings.Contains(read(t, filepath.Join(dir, "observed", "111122223333.global.iw")), "x") {
		t.Error("observed file was touched")
	}
}

func TestTargetAndRemove(t *testing.T) {
	dir := setup(t)
	if _, err := Apply(dir, Upsert{BlockType: "target", Labels: []string{"next"}, Set: map[string]string{"title": `"Next quarter"`}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"new-partner"}, Target: "next"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(dir, DefaultFile))
	if !strings.Contains(got, "target \"next\" {\n  title = \"Next quarter\"\n\n  external \"new-partner\" {\n  }\n}") {
		t.Errorf("target block not as expected:\n%s", got)
	}
	if _, err := Remove(dir, "external", []string{"new-partner"}, "next"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, filepath.Join(dir, DefaultFile)), "new-partner") {
		t.Error("block was not removed")
	}
	if _, err := Remove(dir, "external", []string{"ghost"}, ""); err == nil {
		t.Error("removing a missing block should fail")
	}
}

// TestAddToTargetInOtherFile adds a block to a target that lives in a file
// other than DefaultFile, without creating a second target.
func TestAddToTargetInOtherFile(t *testing.T) {
	dir := setup(t)
	plans := "# plans\ntarget \"next\" {\n  title = \"Next\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "plans.iw"), []byte(plans), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Apply(dir, Upsert{BlockType: "external", Labels: []string{"vendor"}, Target: "next"})
	if err != nil {
		t.Fatal(err)
	}
	if res.File != "plans.iw" || !res.Created {
		t.Errorf("unexpected result %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, DefaultFile)); !os.IsNotExist(err) {
		t.Error("a second file was created")
	}
	if got := read(t, filepath.Join(dir, "plans.iw")); !strings.Contains(got, "# plans") || !strings.Contains(got, "external \"vendor\"") {
		t.Errorf("unexpected file:\n%s", got)
	}
}
