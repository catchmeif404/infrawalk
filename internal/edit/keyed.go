package edit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
)

// OpKind names an edit the viewer's edit mode can ask for. The viewer names
// resources by their key in the scene (service.api, or service["arn:…"] for
// one sync found and nobody named yet); these operations find or create the
// hand-written block for that key.
type OpKind string

const (
	OpTitle            OpKind = "title"
	OpSystem           OpKind = "system"
	OpPlace            OpKind = "place"
	OpUnplace          OpKind = "unplace"
	OpNote             OpKind = "note"
	OpRemoveNote       OpKind = "remove_note"
	OpConnect          OpKind = "connect"
	OpRemoveConnection OpKind = "remove_connection"
	OpMove             OpKind = "move"
	OpNewTarget        OpKind = "new_target"
	OpPlanRemove       OpKind = "plan_remove"
	OpPlanAdd          OpKind = "plan_add"
	OpPlanUndo         OpKind = "plan_undo"
	OpAdd              OpKind = "add"
	OpRemoveResource   OpKind = "remove_resource"
)

// Op is one edit from the viewer. Which fields count depends on Op:
//
//	title              Key, Title ("" removes the hand-written title)
//	system             Key, System ("" removes it)
//	place              Key, In (a box key)
//	unplace            Key (back to where sync found it)
//	note               Key, Text, Name ("" makes a new note)
//	remove_note        Name
//	connect            Key (from), To, Kind, Note; Target to add it to a plan
//	remove_connection  Name (hand-written connections only)
//	move               Target, Key, In
//	new_target         Title (the name is made from it)
//	plan_remove        Target, Key: the plan removes the resource
//	plan_add           Target, Kind, Title, In: the plan adds a resource or box
//	plan_undo          Target, Key: take the plan's change for Key back out
//	add                Kind, Title, In: a new resource or box (work spaces)
//	remove_resource    Key: a hand-written resource with what points at it
type Op struct {
	Op     OpKind `json:"op"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	System string `json:"system"`
	In     string `json:"in"`
	Text   string `json:"text"`
	Name   string `json:"name"`
	To     string `json:"to"`
	Kind   string `json:"kind"`
	Note   string `json:"note"`
	Target string `json:"target"`
}

// ErrUnknownOp is returned for an op the viewer may not ask for.
var ErrUnknownOp = errors.New("unknown edit")

// DoOp runs one viewer edit in dir.
func DoOp(dir string, op Op) (Result, Upsert, error) {
	m := validate.Run(dir).Model
	switch op.Op {
	case OpTitle:
		return setAttr(dir, m, op.Key, lang.AttrTitle, op.Title, Quote)
	case OpSystem:
		return setAttr(dir, m, op.Key, lang.AttrSystem, op.System, func(s string) string { return "system." + s })
	case OpPlace:
		return place(dir, m, op.Key, op.In)
	case OpUnplace:
		return unplace(dir, m, op.Key)
	case OpNote:
		n, err := node(m, op.Key)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		name := op.Name
		if name == "" {
			name = noteName(m, n)
		}
		return DoNote(dir, Note{Name: name, On: refFor(n), Text: op.Text})
	case OpRemoveNote:
		for _, n := range m.Notes {
			if n.Name == op.Name {
				return remove(dir, string(lang.KindNote), n.Name)
			}
		}
		return Result{}, Upsert{}, fmt.Errorf("no note %q", op.Name)
	case OpConnect:
		if op.Target != "" {
			return planConnect(dir, m, op)
		}
		from, err := node(m, op.Key)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		to, err := node(m, op.To)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		name := uniqueName(LabelPart(view.Title(from))+"_to_"+LabelPart(view.Title(to)), connectionNames(m))
		return DoConnect(dir, Connect{From: refFor(from), To: refFor(to), Kind: op.Kind, Note: op.Note, Name: name})
	case OpNewTarget:
		return newTarget(dir, m, op.Title)
	case OpPlanRemove:
		return planRemove(dir, m, op.Target, op.Key)
	case OpPlanAdd:
		return planAdd(dir, m, op)
	case OpPlanUndo:
		return planUndo(dir, m, op.Target, op.Key)
	case OpAdd:
		return addResource(dir, m, op)
	case OpRemoveResource:
		return removeResource(dir, m, op.Key)
	case OpRemoveConnection:
		for _, e := range m.Edges {
			if e.Name == op.Name && !e.Observed {
				return remove(dir, string(lang.KindConnection), e.Name)
			}
		}
		return Result{}, Upsert{}, fmt.Errorf("no hand-written connection %q; connections sync found come back at the next sync, so hide their kind instead", op.Name)
	case OpMove:
		n, err := node(m, op.Key)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		// The new box may exist only in the target (cluster.batch): a
		// reference is written as it is and validate checks it.
		to := op.In
		if box, err := node(m, op.In); err == nil {
			to = refFor(box)
		} else if !RefPattern.MatchString(op.In) {
			return Result{}, Upsert{}, err
		}
		return DoMove(dir, Move{Target: op.Target, Resource: refFor(n), To: to})
	}
	return Result{}, Upsert{}, fmt.Errorf("%w %q", ErrUnknownOp, op.Op)
}

func node(m model.Model, key string) (model.Node, error) {
	for _, n := range m.Nodes {
		if string(n.Key) == key {
			return n, nil
		}
	}
	return model.Node{}, fmt.Errorf("no resource %q on the map", key)
}

// refFor is how hand-written files point at n: service.api, or the ID of a
// resource only sync knows.
func refFor(n model.Node) string {
	if n.Origin == model.OriginObserved {
		return n.ID
	}
	return string(n.Key)
}

// setAttr sets (or, with an empty value, removes) one attribute on the
// hand-written block of key, creating the block for a synced resource.
func setAttr(dir string, m model.Model, key, attr, value string, expr func(string) string) (Result, Upsert, error) {
	n, err := node(m, key)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	if n.Origin == model.OriginObserved {
		if value == "" {
			return Result{}, Upsert{}, fmt.Errorf("%s has no hand-written %s to remove", key, attr)
		}
		a := Annotate{ID: n.ID, Name: newName(m, n)}
		if attr == lang.AttrTitle {
			a.Title = value
		} else {
			a.System = value
		}
		return DoAnnotate(dir, a)
	}
	u := Upsert{BlockType: string(n.Kind), Labels: []string{n.Name}}
	if value == "" {
		u.Unset = []string{attr}
	} else {
		u.Set = map[string]string{attr: expr(value)}
	}
	r, err := Apply(dir, u)
	return r, u, err
}

func place(dir string, m model.Model, key, in string) (Result, Upsert, error) {
	n, err := node(m, key)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	if n.Origin == model.OriginObserved {
		return DoAnnotate(dir, Annotate{ID: n.ID, Name: newName(m, n), In: in})
	}
	attr, expr, err := placement(m.Nodes, n.Kind, in)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	u := Upsert{BlockType: string(n.Kind), Labels: []string{n.Name}, Set: map[string]string{attr: expr}, Unset: otherParents(n.Kind, attr)}
	r, err := Apply(dir, u)
	return r, u, err
}

// unplace removes a hand-written parent, so a synced resource sits where sync
// found it again.
func unplace(dir string, m model.Model, key string) (Result, Upsert, error) {
	n, err := node(m, key)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	if n.Origin != model.OriginMerged {
		return Result{}, Upsert{}, fmt.Errorf("%s was not placed by hand; only a synced resource placed by hand can go back to where sync found it", key)
	}
	u := Upsert{BlockType: string(n.Kind), Labels: []string{n.Name}, Unset: otherParents(n.Kind, "")}
	r, err := Apply(dir, u)
	return r, u, err
}

func remove(dir, blockType, name string) (Result, Upsert, error) {
	u := Upsert{BlockType: blockType, Labels: []string{name}}
	r, err := Remove(dir, blockType, []string{name}, "")
	return r, u, err
}

// newName picks a free hand-written name for a synced resource, from its title.
func newName(m model.Model, n model.Node) string {
	taken := map[string]bool{}
	for _, o := range m.Nodes {
		if o.Kind == n.Kind && o.Name != "" {
			taken[o.Name] = true
		}
	}
	return uniqueName(strings.ReplaceAll(LabelPart(view.Title(n)), "_", "-"), taken)
}

func noteName(m model.Model, n model.Node) string {
	taken := map[string]bool{}
	for _, o := range m.Notes {
		taken[o.Name] = true
	}
	base := n.Name
	if base == "" {
		base = LabelPart(view.Title(n))
	}
	return uniqueName(strings.ReplaceAll(base, "_", "-")+"-note", taken)
}

func connectionNames(m model.Model) map[string]bool {
	taken := map[string]bool{}
	for _, e := range m.Edges {
		taken[e.Name] = true
	}
	return taken
}

// uniqueName returns base, or base-2, base-3 … if taken; it always starts
// with a letter or digit, as block names must.
func uniqueName(base string, taken map[string]bool) string {
	base = strings.TrimLeft(base, "_-")
	if base == "" {
		base = "x"
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func titleOf(n model.Node) string { return view.Title(n) }

// planConnect writes a connection inside a target; its ends may be resources
// the target adds.
func planConnect(dir string, m model.Model, op Op) (Result, Upsert, error) {
	t, err := targetOf(m, op.Target)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	from, fromTitle, err := endIn(m, t, op.Key)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	to, toTitle, err := endIn(m, t, op.To)
	if err != nil {
		return Result{}, Upsert{}, err
	}
	taken := connectionNames(m)
	for _, e := range t.Edges {
		taken[e.Name] = true
	}
	name := uniqueName(LabelPart(fromTitle)+"_to_"+LabelPart(toTitle), taken)
	return DoConnect(dir, Connect{From: from, To: to, Kind: op.Kind, Note: op.Note, Name: name, Target: op.Target})
}
