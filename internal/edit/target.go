package edit

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
)

// Plans (target blocks) drawn in the viewer: a new plan, resources it
// removes, moves and adds, and putting one of those changes back.

func targetOf(m model.Model, name string) (model.Target, error) {
	for _, t := range m.Targets {
		if t.Name == name {
			return t, nil
		}
	}
	return model.Target{}, fmt.Errorf("no plan (target) %q", name)
}

// newTarget writes an empty target named from its title.
func newTarget(dir string, m model.Model, title string) (Result, Upsert, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Result{}, Upsert{}, fmt.Errorf("a new plan needs a title")
	}
	taken := map[string]bool{}
	for _, t := range m.Targets {
		taken[t.Name] = true
	}
	name := uniqueName(strings.ReplaceAll(LabelPart(title), "_", "-"), taken)
	u := Upsert{BlockType: lang.BlockTarget, Labels: []string{name}, Set: map[string]string{lang.AttrTitle: Quote(title)}}
	r, err := Apply(dir, u)
	return r, u, err
}

// setRemoves writes the target's remove list, or drops it when empty.
func setRemoves(dir string, m model.Model, target string, keys []model.NodeKey) (Result, Upsert, error) {
	u := Upsert{BlockType: lang.BlockTarget, Labels: []string{target}}
	if len(keys) == 0 {
		u.Unset = []string{lang.AttrRemove}
	} else {
		refs := make([]string, 0, len(keys))
		for _, k := range keys {
			n, err := node(m, string(k))
			if err != nil {
				return Result{}, Upsert{}, err
			}
			refs = append(refs, RefExpr(refFor(n)))
		}
		u.Set = map[string]string{lang.AttrRemove: "[" + strings.Join(refs, ", ") + "]"}
	}
	r, err := Apply(dir, u)
	return r, u, err
}

// planRemove adds key to the resources the target removes.
func planRemove(dir string, m model.Model, target, key string) (Result, Upsert, error) {
	t, err := targetOf(m, target)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	if _, err := node(m, key); err != nil {
		return Result{}, Upsert{}, err
	}
	keys := append([]model.NodeKey{}, t.Removed...)
	for _, k := range keys {
		if string(k) == key {
			return Result{}, Upsert{}, fmt.Errorf("%s is already removed in this plan", key)
		}
	}
	return setRemoves(dir, m, target, append(keys, model.NodeKey(key)))
}

// planAdd writes a new resource or box inside the target, placed in the box
// `in` (a resource on the map, or a box the target adds).
func planAdd(dir string, m model.Model, op Op) (Result, Upsert, error) {
	t, err := targetOf(m, op.Target)
	if err != nil {
		return Result{}, Upsert{}, err
	}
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
	for _, n := range t.Added {
		if n.Kind == kind {
			taken[n.Name] = true
		}
	}
	name := uniqueName(strings.ReplaceAll(LabelPart(title), "_", "-"), taken)
	set := map[string]string{lang.AttrTitle: Quote(title)}
	if op.In != "" {
		attr, expr, err := targetPlacement(m, t, kind, op.In)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		set[attr] = expr
	}
	u := Upsert{BlockType: string(kind), Labels: []string{name}, Target: op.Target, Set: set}
	r, err := Apply(dir, u)
	return r, u, err
}

// targetPlacement is placement for a box on the map or one the target adds.
func targetPlacement(m model.Model, t model.Target, kind lang.Kind, in string) (string, string, error) {
	for _, a := range t.Added {
		if string(a.Key) != in {
			continue
		}
		spec, _ := lang.SpecFor(kind)
		attr, ok := spec.ParentAttrFor(a.Kind)
		if !ok {
			return "", "", fmt.Errorf("a %s cannot sit in a %s", kind, a.Kind)
		}
		return attr, string(a.Key), nil
	}
	return placement(m.Nodes, kind, in)
}

// planUndo takes one change for key out of the target: a removal, a move, a
// resource or box the target adds, or a connection it adds (key is then the
// connection's scene ID, connection.<name>).
func planUndo(dir string, m model.Model, target, key string) (Result, Upsert, error) {
	t, err := targetOf(m, target)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	for i, k := range t.Removed {
		if string(k) == key {
			keys := append(append([]model.NodeKey{}, t.Removed[:i]...), t.Removed[i+1:]...)
			return setRemoves(dir, m, target, keys)
		}
	}
	for _, mv := range t.Moves {
		if string(mv.Node) == key {
			n, err := node(m, key)
			if err != nil {
				return Result{}, Upsert{}, err
			}
			u := Upsert{BlockType: lang.BlockMove, Target: target}
			r, err := removeMove(dir, target, RefExpr(refFor(n)))
			return r, u, err
		}
	}
	for _, a := range t.Added {
		if string(a.Key) == key {
			u := Upsert{BlockType: string(a.Kind), Labels: []string{a.Name}, Target: target}
			r, err := Remove(dir, string(a.Kind), []string{a.Name}, target)
			return r, u, err
		}
	}
	if name, ok := strings.CutPrefix(key, string(lang.KindConnection)+"."); ok {
		for _, e := range t.Edges {
			if e.Name == name {
				u := Upsert{BlockType: string(lang.KindConnection), Labels: []string{name}, Target: target}
				r, err := Remove(dir, string(lang.KindConnection), []string{name}, target)
				return r, u, err
			}
		}
	}
	return Result{}, Upsert{}, fmt.Errorf("the plan %q does not change %s", target, key)
}

// removeMove deletes the move block of target whose resource is ref.
func removeMove(dir, target, ref string) (Result, error) {
	loc, found, err := find(dir, lang.BlockTarget, []string{target}, "")
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{}, fmt.Errorf("no plan (target) %q in the hand-written files", target)
	}
	body := loc.block.Body()
	for _, b := range body.Blocks() {
		if b.Type() != lang.BlockMove {
			continue
		}
		a := b.Body().GetAttribute(lang.AttrRes)
		if a != nil && strings.TrimSpace(string(a.Expr().BuildTokens(nil).Bytes())) == ref {
			body.RemoveBlock(b)
			return Result{File: filepath.Base(loc.path), Removed: true}, commit(dir, loc)
		}
	}
	return Result{}, fmt.Errorf("the plan %q does not move %s", target, ref)
}

// endIn finds what a connection end in a plan names: a resource on the map,
// or one the target adds. It returns how files refer to it and its title.
func endIn(m model.Model, t model.Target, key string) (string, string, error) {
	if n, err := node(m, key); err == nil {
		return refFor(n), titleOf(n), nil
	}
	for _, a := range t.Added {
		if string(a.Key) == key {
			return key, titleOf(a), nil
		}
	}
	return "", "", fmt.Errorf("no resource %q on the map or in the plan", key)
}
