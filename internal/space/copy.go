package space

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

// block is one block to write into a space.
type block struct {
	kind   lang.Kind
	name   string
	id     string // the synced ID, kept so the space can be compared with the current map
	attrs  map[string]lang.Value
	nested []lang.Nested
}

// Copy writes the current map of root as hand-written blocks: every synced
// resource merged with the block that names it (by id), connections, notes
// and systems. With withTarget, the changes of target are applied on top.
func Copy(root, target string, withTarget bool) ([]byte, error) {
	res := validate.Run(root)
	if res.Diags.HasErrors() {
		return nil, errors.New("the current map has errors; run infrawalk validate and fix them first")
	}
	blocks := merged(res.Config)
	if withTarget {
		var err error
		if blocks, err = applyTarget(res.Config, blocks, target); err != nil {
			return nil, err
		}
	}
	return render(blocks), nil
}

// merged lists the blocks of the current map, a synced resource and the
// hand-written block with its id becoming one block.
func merged(cfg *lang.Config) []block {
	var out []block
	handByID := map[string]int{}
	taken := map[lang.Kind]map[string]bool{}
	take := func(k lang.Kind, n string) {
		if taken[k] == nil {
			taken[k] = map[string]bool{}
		}
		taken[k][n] = true
	}
	for _, it := range cfg.Items {
		if it.Observed {
			continue
		}
		b := block{kind: it.Kind, name: it.Name, attrs: copyAttrs(it.Body.Attrs), nested: it.Body.Nested}
		if id, ok := it.ID(); ok {
			b.id = id
			delete(b.attrs, lang.AttrID)
			handByID[id] = len(out)
		}
		take(it.Kind, it.Name)
		out = append(out, b)
	}
	for _, it := range cfg.Items {
		if !it.Observed {
			continue
		}
		if i, ok := handByID[it.Name]; ok && lang.MatchesObserved(out[i].kind, it) {
			// The hand-written block wins attribute by attribute.
			attrs := copyAttrs(it.Body.Attrs)
			for k, v := range out[i].attrs {
				attrs[k] = v
			}
			out[i].attrs = attrs
			if len(out[i].nested) == 0 {
				out[i].nested = it.Body.Nested
			}
			continue
		}
		b := block{kind: it.Kind, attrs: copyAttrs(it.Body.Attrs), nested: it.Body.Nested}
		if lang.IsResourceKind(it.Kind) {
			b.id = it.Name
		}
		b.name = unique(nameFrom(b), taken[it.Kind])
		take(it.Kind, b.name)
		out = append(out, b)
	}
	return out
}

// nameFrom makes a block name for a synced resource or connection from what
// it shows: its title, else the end of its ID; for a connection, its ends.
func nameFrom(b block) string {
	if b.kind == lang.KindConnection {
		return part(refText(b.attrs[lang.AttrFrom])) + "_to_" + part(refText(b.attrs[lang.AttrTo]))
	}
	if t := b.attrs[lang.AttrTitle].Str; t != "" {
		return strings.ReplaceAll(part(t), "_", "-")
	}
	return strings.ReplaceAll(part(b.id), "_", "-")
}

func part(s string) string { return strings.Trim(edit.LabelPart(s), "_-") }

func refText(v lang.Value) string {
	if len(v.Refs) == 0 {
		return ""
	}
	r := v.Refs[0]
	if r.ByID {
		return r.ID
	}
	return r.Name
}

func unique(base string, taken map[string]bool) string {
	if base == "" {
		base = "x"
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func copyAttrs(m map[string]lang.Value) map[string]lang.Value {
	out := make(map[string]lang.Value, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// applyTarget takes the target's changes into blocks: removed resources go
// (with what points at them), moved ones get their new box, added blocks are
// appended.
func applyTarget(cfg *lang.Config, blocks []block, name string) ([]block, error) {
	var t *lang.Target
	for i := range cfg.Targets {
		if cfg.Targets[i].Name == name {
			t = &cfg.Targets[i]
		}
	}
	if t == nil {
		return nil, fmt.Errorf("no target %q", name)
	}
	find := func(r lang.Ref) int {
		for i, b := range blocks {
			if (r.ByID && b.id == r.ID) || (!r.ByID && b.kind == r.Kind && b.name == r.Name) {
				return i
			}
		}
		return -1
	}
	for _, mv := range t.Moves {
		i := find(mv.Resource)
		if i < 0 {
			return nil, fmt.Errorf("target %q moves %s, which is not on the map", name, mv.Resource)
		}
		toKind := mv.To.Kind
		if mv.To.ByID {
			if j := find(mv.To); j >= 0 {
				toKind = blocks[j].kind
			}
		}
		spec, _ := lang.SpecFor(blocks[i].kind)
		attr, ok := spec.ParentAttrFor(toKind)
		if !ok {
			return nil, fmt.Errorf("target %q moves a %s into a %s", name, blocks[i].kind, toKind)
		}
		for _, a := range spec.ParentAttrs() {
			delete(blocks[i].attrs, a)
		}
		blocks[i].attrs[attr] = lang.Value{Type: lang.TypeRef, Refs: []lang.Ref{mv.To}}
	}
	gone := map[int]bool{}
	for _, r := range t.Remove {
		if i := find(r); i >= 0 {
			gone[i] = true
		}
	}
	var out []block
	for i, b := range blocks {
		if gone[i] || pointsAt(b, blocks, gone) {
			continue
		}
		out = append(out, b)
	}
	for _, it := range t.Items {
		out = append(out, block{kind: it.Kind, name: it.Name, attrs: copyAttrs(it.Body.Attrs), nested: it.Body.Nested})
	}
	return out, nil
}

// pointsAt reports whether b is a connection or note that refers to a block
// being removed.
func pointsAt(b block, blocks []block, gone map[int]bool) bool {
	if b.kind != lang.KindConnection && b.kind != lang.KindNote {
		return false
	}
	for _, attr := range []string{lang.AttrFrom, lang.AttrTo, lang.AttrOn} {
		for _, r := range b.attrs[attr].Refs {
			for i := range gone {
				g := blocks[i]
				if (r.ByID && g.id == r.ID) || (!r.ByID && g.kind == r.Kind && g.name == r.Name) {
					return true
				}
			}
		}
	}
	return false
}

// render writes blocks as one formatted file: id, title and system first,
// then the attributes in schema order, then nested blocks.
func render(blocks []block) []byte {
	var b strings.Builder
	b.WriteString("# Copied from the current map. The id of each block links it to the resource sync read.\n")
	for _, bl := range blocks {
		fmt.Fprintf(&b, "\n%s %s {\n", bl.kind, strconv.Quote(bl.name))
		if bl.id != "" {
			fmt.Fprintf(&b, "%s = %s\n", lang.AttrID, edit.Quote(bl.id))
		}
		writeAttrs(&b, bl.kind, bl.attrs)
		writeNested(&b, bl.nested)
		b.WriteString("}\n")
	}
	return hclwrite.Format([]byte(b.String()))
}

func writeAttrs(b *strings.Builder, kind lang.Kind, attrs map[string]lang.Value) {
	var order []string
	seen := map[string]bool{}
	for _, n := range []string{lang.AttrTitle, lang.AttrSystem} {
		if _, ok := attrs[n]; ok {
			order, seen[n] = append(order, n), true
		}
	}
	if spec, ok := lang.SpecFor(kind); ok {
		for _, a := range spec.Attrs {
			if _, ok := attrs[a.Name]; ok && !seen[a.Name] {
				order, seen[a.Name] = append(order, a.Name), true
			}
		}
	}
	var rest []string
	for n := range attrs {
		if !seen[n] && n != lang.AttrID {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	for _, n := range append(order, rest...) {
		fmt.Fprintf(b, "%s = %s\n", n, expr(attrs[n]))
	}
}

func writeNested(b *strings.Builder, nested []lang.Nested) {
	for _, n := range nested {
		fmt.Fprintf(b, "%s {\n", n.Type)
		var names []string
		for k := range n.Body.Attrs {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			fmt.Fprintf(b, "%s = %s\n", k, expr(n.Body.Attrs[k]))
		}
		writeNested(b, n.Body.Nested)
		b.WriteString("}\n")
	}
}

// expr renders a decoded value back as HCL.
func expr(v lang.Value) string {
	switch v.Type {
	case lang.TypeBool:
		return strconv.FormatBool(v.Bool)
	case lang.TypeNumber:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	case lang.TypeStringList:
		parts := make([]string, len(v.List))
		for i, s := range v.List {
			parts[i] = edit.Quote(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case lang.TypeStringMap:
		keys := make([]string, 0, len(v.Map))
		for k := range v.Map {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = edit.Quote(k) + " = " + edit.Quote(v.Map[k])
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case lang.TypeRef:
		if len(v.Refs) == 0 {
			return `""`
		}
		return ref(v.Refs[0])
	case lang.TypeRefList:
		parts := make([]string, len(v.Refs))
		for i, r := range v.Refs {
			parts[i] = ref(r)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return edit.Quote(v.Str)
}

func ref(r lang.Ref) string {
	if r.ByID {
		return edit.Quote(r.ID)
	}
	return string(r.Kind) + "." + r.Name
}
