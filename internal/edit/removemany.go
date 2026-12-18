package edit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/hashicorp/hcl/v2"
)

// BlockRef names one top-level hand-written block.
type BlockRef struct {
	Type string
	Name string
}

// RemoveMany deletes several top-level blocks at once and validates once, so
// a resource can go together with what points at it. Every file it touched is
// put back if the result has new errors. Each block's text is cut out of its
// file; the rest of the file keeps its bytes.
func RemoveMany(dir string, refs []BlockRef) (Result, error) {
	if len(refs) == 0 {
		return Result{}, fmt.Errorf("nothing to remove")
	}
	before := errorSet(validate.Run(dir).Diags)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{}, err
	}
	type cut struct{ start, end int }
	originals := map[string][]byte{}
	found := map[BlockRef]bool{}
	for _, e := range entries {
		if e.IsDir() || !lang.IsMapFile(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			return Result{}, err
		}
		var cuts []cut
		for _, r := range refs {
			if s, end, ok := blockRange(src, r.Type, []string{r.Name}); ok {
				if end < len(src) && src[end] == '\n' {
					end++
				}
				if bytes.HasSuffix(src[:s], []byte("\n\n")) {
					s--
				}
				cuts = append(cuts, cut{s, end})
				found[r] = true
			}
		}
		if len(cuts) == 0 {
			continue
		}
		sort.Slice(cuts, func(i, j int) bool { return cuts[i].start > cuts[j].start })
		out := append([]byte{}, src...)
		for _, c := range cuts {
			out = append(out[:c.start], out[c.end:]...)
		}
		originals[path] = src
		if err := writeAtomic(path, out); err != nil {
			restore(originals)
			return Result{}, err
		}
	}
	for _, r := range refs {
		if !found[r] {
			restore(originals)
			return Result{}, fmt.Errorf("no %s %q in the hand-written files", r.Type, r.Name)
		}
	}
	var added []string
	for _, d := range validate.Run(dir).Diags {
		if d.Severity == hcl.DiagError && before[diagKey(d)] == 0 {
			added = append(added, diagText(dir, d))
		} else if d.Severity == hcl.DiagError {
			before[diagKey(d)]--
		}
	}
	if len(added) > 0 {
		restore(originals)
		return Result{}, fmt.Errorf("%w, the files were left unchanged:\n%s", ErrRejected, strings.Join(added, "\n"))
	}
	var files []string
	for p := range originals {
		files = append(files, filepath.Base(p))
	}
	sort.Strings(files)
	return Result{File: strings.Join(files, ", "), Removed: true}, nil
}

func restore(originals map[string][]byte) {
	for p, b := range originals {
		_ = writeAtomic(p, b)
	}
}

// removeResource removes a hand-written resource with everything that would
// break without it: the resources inside it, and connections and notes that
// point at any of them.
func removeResource(dir string, m model.Model, key string) (Result, Upsert, error) {
	n, err := node(m, key)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	if n.Origin != model.OriginDeclared {
		return Result{}, Upsert{}, fmt.Errorf("%s comes from sync and returns at the next sync; remove it in a work space, or hide it", key)
	}
	gone := map[model.NodeKey]bool{n.Key: true}
	for changed := true; changed; {
		changed = false
		for _, c := range m.Nodes {
			if c.HasParent && gone[c.Parent] && !gone[c.Key] {
				if c.Origin != model.OriginDeclared {
					return Result{}, Upsert{}, fmt.Errorf("%s holds %s, which comes from sync", key, c.Key)
				}
				gone[c.Key], changed = true, true
			}
		}
	}
	var refs []BlockRef
	for _, c := range m.Nodes {
		if gone[c.Key] {
			refs = append(refs, BlockRef{Type: string(c.Kind), Name: c.Name})
		}
	}
	for _, e := range m.Edges {
		if !e.Observed && (gone[e.From] || gone[e.To]) {
			refs = append(refs, BlockRef{Type: string(lang.KindConnection), Name: e.Name})
		}
	}
	for _, note := range m.Notes {
		if gone[note.On] {
			refs = append(refs, BlockRef{Type: string(lang.KindNote), Name: note.Name})
		}
	}
	r, err := RemoveMany(dir, refs)
	return r, Upsert{BlockType: string(n.Kind), Labels: []string{n.Name}}, err
}

// addResource writes a new resource or box, placed in the box in.
func addResource(dir string, m model.Model, op Op) (Result, Upsert, error) {
	kind := lang.Kind(op.Kind)
	if !lang.IsResourceKind(kind) {
		return Result{}, Upsert{}, fmt.Errorf("%q is not a resource kind", op.Kind)
	}
	title := strings.TrimSpace(op.Title)
	if title == "" {
		return Result{}, Upsert{}, fmt.Errorf("a new %s needs a title", kind)
	}
	taken := map[string]bool{}
	for _, n := range m.Nodes {
		if n.Kind == kind {
			taken[n.Name] = true
		}
	}
	set := map[string]string{lang.AttrTitle: Quote(title)}
	if spec, _ := lang.SpecFor(kind); op.In == "" && spec.ParentRequired {
		var kinds []string
		for _, k := range spec.ParentKinds() {
			kinds = append(kinds, string(k))
		}
		return Result{}, Upsert{}, fmt.Errorf("a %s needs a box to sit in (%s): pick that box and add it there", kind, strings.Join(kinds, ", "))
	}
	if op.In != "" {
		attr, expr, err := placement(m.Nodes, kind, op.In)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		set[attr] = expr
	}
	u := Upsert{BlockType: string(kind), Labels: []string{uniqueName(nameBase(title, kind), taken)}, Set: set}
	r, err := Apply(dir, u)
	return r, u, err
}

// nameBase makes a block name from a title; a title with no ASCII letters or
// digits (Korean, say) is named after its kind instead: vpc, vpc-2 …
func nameBase(title string, kind lang.Kind) string {
	base := strings.Trim(strings.ReplaceAll(LabelPart(title), "_", "-"), "-")
	if base == "" || base == "x" {
		return strings.ReplaceAll(string(kind), "_", "-")
	}
	return base
}

