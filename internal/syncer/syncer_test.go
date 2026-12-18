package syncer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// A sync that skipped parts leaves a sync_status file; the next sync that
// reads everything removes it with the account's other stale files.
func TestStatusFileComesAndGoes(t *testing.T) {
	dir := t.TempDir()
	src := lang.Source{Type: "cloudflare", Name: "edge"}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, "Edge")
	acct := observed.File{Provider: "cloudflare", Account: "abc", Scope: observed.GlobalScope,
		Blocks: []observed.Block{{Kind: lang.KindAccount, Label: "cf:abc", Attrs: attrs}}}

	files := withStatus([]observed.File{acct}, src, "cloudflare", "abc", []string{"DNS: HTTP 403"})
	if err := observed.Write(dir, files); err != nil {
		t.Fatal(err)
	}
	status := filepath.Join(dir, "cloudflare.abc.sync"+lang.FileSuffix)
	b, err := os.ReadFile(status)
	if err != nil {
		t.Fatalf("no status file: %v", err)
	}
	want := "sync_status \"edge\" {\n  type    = \"cloudflare\"\n  account = \"cf:abc\"\n  skipped = [\"DNS: HTTP 403\"]\n}\n"
	if got := string(b); !strings.Contains(got, want) {
		t.Errorf("status file:\n%s\nwant it to hold:\n%s", got, want)
	}

	if err := observed.Write(dir, withStatus([]observed.File{acct}, src, "cloudflare", "abc", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(status); !os.IsNotExist(err) {
		t.Errorf("a complete sync must remove the status file (err %v)", err)
	}
}

