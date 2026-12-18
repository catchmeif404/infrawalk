package space

import (
	"github.com/catchmeif404/infrawalk/internal/testutil"
	"os"
	"path/filepath"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
)

func demoCopy(t *testing.T) string {
	t.Helper()
	return testutil.Demo(t)
}

func TestCopyOfCurrentValidates(t *testing.T) {
	root := demoCopy(t)
	info, err := Create(root, "Copy of now", FromCurrent)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, Dir, info.Name)
	res := validate.Run(dir)
	for _, d := range res.Diags {
		t.Logf("%d: %s: %s", d.Severity, d.Summary, d.Detail)
	}
	if res.Diags.HasErrors() {
		t.Fatal("copied space does not validate")
	}
	cur := validate.Run(root).Model
	if len(res.Model.Nodes) != len(cur.Nodes) || len(res.Model.Edges) != len(cur.Edges) {
		t.Errorf("copy has %d nodes and %d edges, current %d and %d", len(res.Model.Nodes), len(res.Model.Edges), len(cur.Nodes), len(cur.Edges))
	}
}

// changes counts the marks of a scene: added, removed, moved resources and
// boxes, and added connections.
func changes(s view.Scene) [4]int {
	var c [4]int
	count := func(ch view.Change) {
		switch ch {
		case view.ChangeAdded:
			c[0]++
		case view.ChangeRemoved:
			c[1]++
		case view.ChangeMoved:
			c[2]++
		}
	}
	for _, n := range s.Nodes {
		count(n.Change)
	}
	for _, b := range s.Boxes {
		if b.Info != nil {
			count(b.Info.Change)
		}
	}
	for _, e := range s.Edges {
		if e.Change == view.ChangeAdded {
			c[3]++
		}
	}
	return c
}

func spaceScene(t *testing.T, root, name string) view.Scene {
	t.Helper()
	dir, _ := Path(root, name)
	return view.BuildSpace(view.SpaceMeta{Name: name, Compare: true}, validate.Run(root).Model, validate.Run(dir).Model)
}

func TestComparedSpaces(t *testing.T) {
	root := demoCopy(t)
	same, err := Create(root, "Same as now", FromCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if got := changes(spaceScene(t, root, same.Name)); got != [4]int{} {
		t.Errorf("a copy of the current map shows changes %v, want none", got)
	}

	// The demo target as a space shows what the target showed, and the
	// target block is gone.
	var target view.Scene
	for _, s := range view.Build("demo", validate.Run(root).Model).Targets {
		if s.Name == "split-batch" {
			target = s
		}
	}
	plan, err := Create(root, "Split batch", FromTarget+"split-batch")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(validate.Run(root).Config.Targets); n != 0 {
		t.Errorf("%d targets left after moving the demo target into a space", n)
	}
	if got, want := changes(spaceScene(t, root, plan.Name)), changes(target); got != want {
		t.Errorf("space from target shows %v (added, removed, moved, new connections), the target showed %v", got, want)
	}
}

func TestSpaceNamesStayInside(t *testing.T) {
	for _, bad := range []string{"../x", "a/b", ".hidden", "", "UP"} {
		if _, err := Path(t.TempDir(), bad); err == nil {
			t.Errorf("space name %q was accepted", bad)
		}
	}
	root := demoCopy(t)
	a, _ := Create(root, "Plan", FromEmpty)
	b, _ := Create(root, "Plan", FromEmpty)
	if a.Name == b.Name {
		t.Errorf("two spaces got the same folder %q", a.Name)
	}
	if err := Delete(root, a.Name); err != nil {
		t.Fatal(err)
	}
	if got := List(root); len(got) != 1 || got[0].Name != b.Name {
		t.Errorf("after delete: %+v", got)
	}
}

func TestRemoveAndAddInSpace(t *testing.T) {
	root := demoCopy(t)
	info, err := Create(root, "Edit me", FromCurrent)
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := Path(root, info.Name)
	before := validate.Run(dir).Model
	// Removing the VPC takes its subnets, cluster, services and every
	// connection and note that pointed at them, in one validated step.
	if _, _, err := edit.DoOp(dir, edit.Op{Op: edit.OpRemoveResource, Key: "vpc.main"}); err != nil {
		t.Fatal(err)
	}
	after := validate.Run(dir)
	if after.Diags.HasErrors() {
		t.Fatalf("space has errors after removing the VPC: %v", after.Diags)
	}
	for _, n := range after.Model.Nodes {
		if n.Key == "vpc.main" || n.Key == "service.api" || n.Key == "cluster.core" {
			t.Errorf("%s is still there", n.Key)
		}
	}
	if len(after.Model.Edges) >= len(before.Edges) || len(after.Model.Notes) >= len(before.Notes)+1 {
		t.Errorf("edges %d -> %d, notes %d -> %d", len(before.Edges), len(after.Model.Edges), len(before.Notes), len(after.Model.Notes))
	}
	// Add a new VPC and a service in it.
	if _, _, err := edit.DoOp(dir, edit.Op{Op: edit.OpAdd, Kind: "vpc", Title: "New VPC", In: "account.demo-prod"}); err != nil {
		// The account's name in the copy comes from its title.
		t.Fatal(err)
	}
	if _, _, err := edit.DoOp(dir, edit.Op{Op: edit.OpAdd, Kind: "cluster", Title: "Apps", In: "vpc.new-vpc"}); err != nil {
		t.Fatal(err)
	}
	if res := validate.Run(dir); res.Diags.HasErrors() {
		t.Fatalf("space has errors after adding: %v", res.Diags)
	}
	// In the current map, a synced resource cannot be removed.
	if _, _, err := edit.DoOp(root, edit.Op{Op: edit.OpRemoveResource, Key: "vpc.main"}); err == nil {
		t.Error("removing a synced resource from the current map was accepted")
	}
}

func TestDeleteAndLinksAreSafe(t *testing.T) {
	root := demoCopy(t)
	info, err := Create(root, "Keep", FromEmpty)
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := Path(root, info.Name)
	// A space holding other files is not deleted (undo brings back map files only).
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Delete(root, info.Name); err == nil {
		t.Error("a space with other files was deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
		t.Error("the other file is gone")
	}
	// A link in spaces/ is not a space: no edit can go through it.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, Dir, "evil")); err != nil {
		t.Skip("cannot make a symlink here")
	}
	if _, err := Existing(root, "evil"); err == nil {
		t.Error("a linked folder was taken as a space")
	}
	if err := Delete(root, "evil"); err == nil {
		t.Error("a linked folder was deleted as a space")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("the link target is gone")
	}
}
