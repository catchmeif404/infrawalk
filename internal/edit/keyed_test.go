package edit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/validate"
)

// demoCopy copies examples/demo into a temporary directory.
func demoCopy(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples", "demo")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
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
	return dst
}

// block returns the text of the block that starts with head in file.
func block(t *testing.T, file, head string) string {
	t.Helper()
	text := read(t, file)
	i := strings.Index(text, head)
	if i < 0 {
		t.Fatalf("no %q in %s", head, file)
	}
	j := strings.Index(text[i:], "\n}")
	return text[i : i+j+2]
}

func mustOp(t *testing.T, dir string, op Op) Result {
	t.Helper()
	res, _, err := DoOp(dir, op)
	if err != nil {
		t.Fatalf("%s: %v", op.Op, err)
	}
	if diags := validate.Run(dir).Diags; diags.HasErrors() {
		t.Fatalf("%s left errors: %v", op.Op, diags)
	}
	return res
}

func TestPlaceAndUnplace(t *testing.T) {
	dir := demoCopy(t)
	store := filepath.Join(dir, "store.iw")
	mustOp(t, dir, Op{Op: OpPlace, Key: "function.thumbs", In: "vpc.main"})
	if b := block(t, store, `function "thumbs"`); !strings.Contains(b, "vpc") || !strings.Contains(b, "vpc.main") {
		t.Errorf("after place:\n%s", b)
	}
	mustOp(t, dir, Op{Op: OpUnplace, Key: "function.thumbs"})
	if b := block(t, store, `function "thumbs"`); strings.Contains(b, "vpc.main") {
		t.Errorf("after unplace:\n%s", b)
	}
}

func TestSystemSetAndRemove(t *testing.T) {
	dir := demoCopy(t)
	store := filepath.Join(dir, "store.iw")
	mustOp(t, dir, Op{Op: OpSystem, Key: "service.api", System: "platform"})
	if b := block(t, store, `service "api"`); !strings.Contains(b, "system.platform") {
		t.Errorf("after system:\n%s", b)
	}
	mustOp(t, dir, Op{Op: OpSystem, Key: "service.api"})
	if b := block(t, store, `service "api"`); strings.Contains(b, "system") {
		t.Errorf("after removing system:\n%s", b)
	}
	// An unknown system breaks validation, so the file goes back as it was.
	before := read(t, store)
	if _, _, err := DoOp(dir, Op{Op: OpSystem, Key: "service.api", System: "nope"}); err == nil {
		t.Error("an unknown system was accepted")
	}
	if read(t, store) != before {
		t.Error("a rejected edit changed store.iw")
	}
}

func TestNoteAddAndRemove(t *testing.T) {
	dir := demoCopy(t)
	res := mustOp(t, dir, Op{Op: OpNote, Key: "service.api", Text: "first"})
	res2 := mustOp(t, dir, Op{Op: OpNote, Key: "service.api", Text: "second"})
	text := read(t, filepath.Join(dir, res.File))
	if !strings.Contains(text, `note "api-note"`) || !strings.Contains(text, `note "api-note-2"`) {
		t.Fatalf("two notes should get two names:\n%s", text)
	}
	mustOp(t, dir, Op{Op: OpRemoveNote, Name: "api-note"})
	if text := read(t, filepath.Join(dir, res2.File)); strings.Contains(text, `note "api-note" `) || !strings.Contains(text, "second") {
		t.Errorf("after removing api-note:\n%s", text)
	}
}

func TestOpRefusals(t *testing.T) {
	dir := demoCopy(t)
	for _, op := range []Op{
		{Op: OpUnplace, Key: "external.github"},                              // hand-written, has no synced place
		{Op: OpTitle, Key: "service.nope", Title: "x"},                       // not on the map
		{Op: OpRemoveConnection, Name: "no-such-connection"},                 // nothing to remove
		{Op: OpConnect, Key: "service.api", To: "service.web", Kind: "smtp"}, // not a connection kind
		{Op: "upsert_block"},
	} {
		if _, _, err := DoOp(dir, op); err == nil {
			t.Errorf("%+v was accepted", op)
		}
	}
}

func TestUniqueName(t *testing.T) {
	taken := map[string]bool{"api": true, "api-2": true}
	if got := uniqueName("api", taken); got != "api-3" {
		t.Errorf("uniqueName = %q, want api-3", got)
	}
	if got := uniqueName("_x", nil); got != "x" {
		t.Errorf("uniqueName(_x) = %q", got)
	}
}

func TestCommitRefusesFileChangedMeanwhile(t *testing.T) {
	dir := demoCopy(t)
	path := filepath.Join(dir, "store.iw")
	loc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	loc.file.Body().AppendNewBlock("note", []string{"x"})
	hand := read(t, path) + "\n# written by someone else\n"
	if err := os.WriteFile(path, []byte(hand), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := commit(dir, loc); !errors.Is(err, ErrChanged) {
		t.Fatalf("commit after a change on disk: %v, want ErrChanged", err)
	}
	if read(t, path) != hand {
		t.Error("the other writer's change was overwritten")
	}
}

func TestConnectWritesReadableOrder(t *testing.T) {
	dir := demoCopy(t)
	res := mustOp(t, dir, Op{Op: OpConnect, Key: "service.web", To: "service.api", Kind: "http", Note: "web.yaml api_url"})
	text := read(t, filepath.Join(dir, res.File))
	order := []string{"from", "to", "kind", "via", "note"}
	last := -1
	for _, a := range order {
		i := strings.Index(text, "\n  "+a+" ")
		if i < 0 || i < last {
			t.Fatalf("attributes not in the order %v:\n%s", order, text)
		}
		last = i
	}
	mustOp(t, dir, Op{Op: OpRemoveConnection, Name: "store_web_to_store_api"})
}

func TestPlans(t *testing.T) {
	dir := demoCopy(t)
	targets := filepath.Join(dir, "targets.iw")

	// A new plan is named from its title.
	res := mustOp(t, dir, Op{Op: OpNewTarget, Title: "Split the API"})
	if !strings.Contains(read(t, filepath.Join(dir, res.File)), `target "split-the-api"`) {
		t.Fatalf("new plan not written:\n%s", read(t, filepath.Join(dir, res.File)))
	}

	// Removing in the demo plan extends its remove list; undo takes it out.
	mustOp(t, dir, Op{Op: OpPlanRemove, Target: "split-batch", Key: "service.web"})
	if b := block(t, targets, `target "split-batch"`); !strings.Contains(b, "service.web") {
		t.Fatalf("remove list:\n%s", b)
	}
	mustOp(t, dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "service.web"})
	mustOp(t, dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "cache.sessions"})
	if b := read(t, targets); strings.Contains(b, "remove") {
		t.Errorf("an empty remove list should be dropped:\n%s", b)
	}

	// Add a service inside the box the plan adds, connect it, then undo both.
	mustOp(t, dir, Op{Op: OpPlanAdd, Target: "split-batch", Kind: "service", Title: "Batch runner", In: "cluster.batch"})
	if b := read(t, targets); !strings.Contains(b, `service "batch-runner"`) || !strings.Contains(b, "cluster = cluster.batch") {
		t.Fatalf("added service:\n%s", b)
	}
	mustOp(t, dir, Op{Op: OpConnect, Target: "split-batch", Key: "service.batch-runner", To: "service.api", Kind: "http"})
	mustOp(t, dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "connection.batch_runner_to_store_api"})
	mustOp(t, dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "service.batch-runner"})

	// The demo's move of the worker can be taken out too.
	mustOp(t, dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "service.worker"})
	if b := read(t, targets); strings.Contains(b, "move {") || strings.Contains(b, "batch-runner") {
		t.Errorf("after undoing the move and the added service:\n%s", b)
	}
	if _, _, err := DoOp(dir, Op{Op: OpPlanUndo, Target: "split-batch", Key: "service.web"}); err == nil {
		t.Error("undoing a change the plan does not make was accepted")
	}
}

// An edit lines up only the block it changes; the rest of the file keeps its
// bytes, so git diff shows the edit and nothing else.
func TestEditKeepsOtherBlocksAsWritten(t *testing.T) {
	dir := demoCopy(t)
	store := filepath.Join(dir, "store.iw")
	before := read(t, store)
	mustOp(t, dir, Op{Op: OpTitle, Key: "service.api", Title: "Store API v2"})
	after := read(t, store)
	apiBefore, apiAfter := block(t, store, `service "api"`), ""
	_ = apiBefore
	apiAfter = block(t, store, `service "api"`)
	if !strings.Contains(apiAfter, `title  = "Store API v2"`) {
		t.Errorf("edited block not lined up:\n%s", apiAfter)
	}
	// Everything outside the service "api" block is unchanged.
	cut := func(text string) string {
		i := strings.Index(text, `service "api"`)
		j := strings.Index(text[i:], "\n}") + i + 2
		return text[:i] + text[j:]
	}
	if cut(before) != cut(after) {
		t.Errorf("an edit changed other blocks in store.iw")
	}

	// A move added inside a target is indented with the target.
	targets := filepath.Join(dir, "targets.iw")
	mustOp(t, dir, Op{Op: OpMove, Target: "split-batch", Key: "service.web", In: "cluster.batch"})
	if b := block(t, targets, `target "split-batch"`); !strings.Contains(b, "\n  move {\n    resource = service.web\n    to       = cluster.batch\n  }") {
		t.Errorf("move inside the target is not indented:\n%s", b)
	}
}

// Adding a block to a file and removing it again gives back the same bytes.
func TestAddThenRemoveRestoresFile(t *testing.T) {
	dir := demoCopy(t)
	store := filepath.Join(dir, "store.iw")
	before := read(t, store)
	if _, err := Apply(dir, Upsert{BlockType: "note", Labels: []string{"tmp"}, File: "store.iw",
		Set: map[string]string{"on": "service.api", "text": `"temporary"`}}); err != nil {
		t.Fatal(err)
	}
	added := read(t, store)
	if !strings.HasPrefix(added, strings.TrimRight(before, "\n")) || !strings.Contains(added, `note "tmp"`) {
		t.Fatalf("adding a note changed what was there:\n%s", added)
	}
	if _, err := Remove(dir, "note", []string{"tmp"}, ""); err != nil {
		t.Fatal(err)
	}
	if after := read(t, store); after != before {
		t.Errorf("add then remove did not restore store.iw:\n--- before\n%s\n--- after\n%s", before, after)
	}
}
