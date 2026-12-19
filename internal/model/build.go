package model

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/hashicorp/hcl/v2"
)

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// scope is what references can see.
type scope struct {
	// byName: hand-written names per kind.
	byName map[lang.Kind]map[string]NodeKey
	// byID: ID (observed label or id attribute) to node.
	byID    map[string]NodeKey
	nodes   map[NodeKey]*Node
	systems map[string]bool
}

func (s *scope) clone() *scope {
	c := &scope{byName: map[lang.Kind]map[string]NodeKey{}, byID: map[string]NodeKey{}, nodes: map[NodeKey]*Node{}, systems: s.systems}
	for k, m := range s.byName {
		c.byName[k] = map[string]NodeKey{}
		for n, key := range m {
			c.byName[k][n] = key
		}
	}
	for id, key := range s.byID {
		c.byID[id] = key
	}
	for key, n := range s.nodes {
		c.nodes[key] = n
	}
	return c
}

func (s *scope) addName(kind lang.Kind, name string, key NodeKey) {
	if s.byName[kind] == nil {
		s.byName[kind] = map[string]NodeKey{}
	}
	s.byName[kind][name] = key
}

func namedKey(kind lang.Kind, name string) NodeKey { return NodeKey(string(kind) + "." + name) }

func observedKey(kind lang.Kind, awsID string) NodeKey {
	return NodeKey(fmt.Sprintf("%s[%q]", kind, awsID))
}

// Build merges and resolves cfg. Errors in diags mean the model is incomplete.
func Build(cfg *lang.Config) (Model, hcl.Diagnostics) {
	b := &builder{sc: &scope{byName: map[lang.Kind]map[string]NodeKey{}, byID: map[string]NodeKey{}, nodes: map[NodeKey]*Node{}, systems: map[string]bool{}}}
	var m Model
	b.systems(cfg, &m)
	order := b.nodes(cfg)
	for _, key := range order {
		b.resolveNode(b.sc, b.sc.nodes[key])
	}
	for _, key := range order {
		m.Nodes = append(m.Nodes, *b.sc.nodes[key])
	}
	m.Edges = normalizePermissions(b.edges(b.sc, cfg.Items), cfg.BasedOn == "current")
	m.Edges = append(m.Edges, hostLinks(m.Nodes, m.Edges)...)
	m.Edges = append(m.Edges, endpointLinks(m.Nodes, m.Edges)...)
	m.Notes = b.notes(cfg)
	m.Targets = b.targets(cfg)
	for _, st := range cfg.SyncStatuses {
		if len(st.Skipped) == 0 {
			continue
		}
		g := Gap{Source: st.Source, Type: st.Type, Skipped: st.Skipped}
		g.Account, g.HasAccount = b.sc.byID[st.Account]
		m.Gaps = append(m.Gaps, g)
	}
	return m, b.diags
}

type builder struct {
	sc    *scope
	diags hcl.Diagnostics
	// declRange remembers where each hand-written name was first declared.
	declRange map[NodeKey]hcl.Range
}

func (b *builder) errorf(subject hcl.Range, summary, format string, args ...any) {
	b.diags = append(b.diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: summary, Detail: fmt.Sprintf(format, args...), Subject: subject.Ptr()})
}

func (b *builder) warnf(subject hcl.Range, summary, format string, args ...any) {
	b.diags = append(b.diags, &hcl.Diagnostic{Severity: hcl.DiagWarning, Summary: summary, Detail: fmt.Sprintf(format, args...), Subject: subject.Ptr()})
}

func (b *builder) systems(cfg *lang.Config, m *Model) {
	seen := map[string]hcl.Range{}
	for _, it := range cfg.Items {
		if it.Kind != lang.KindSystem {
			continue
		}
		if prev, dup := seen[it.Name]; dup {
			b.errorf(it.LabelRange, "Duplicate system", "system %q was already declared at %s.", it.Name, prev)
			continue
		}
		seen[it.Name] = it.DeclRange
		s := System{Name: it.Name, Title: it.Body.Attrs[lang.AttrTitle].Str, Color: it.Body.Attrs[lang.AttrColor].Str}
		if v, ok := it.Body.Attrs[lang.AttrColor]; ok && !colorPattern.MatchString(v.Str) {
			b.errorf(v.Range, "Invalid color", "color must be #RRGGBB, like \"#2F6BEB\".")
		}
		b.sc.systems[it.Name] = true
		m.Systems = append(m.Systems, s)
	}
}

// nodes creates one node per resource, merging hand-written blocks into
// observed ones through id. It returns the node keys in a stable order.
func (b *builder) nodes(cfg *lang.Config) []NodeKey {
	b.declRange = map[NodeKey]hcl.Range{}
	observedByID := map[string]lang.Item{}
	var order []NodeKey

	for _, it := range cfg.Items {
		if !it.Observed || !lang.IsResourceKind(it.Kind) {
			continue
		}
		if prev, dup := observedByID[it.Name]; dup {
			b.errorf(it.LabelRange, "Duplicate ID", "%q is already in the observed files at %s.", it.Name, prev.DeclRange)
			continue
		}
		observedByID[it.Name] = it
	}

	merged := map[string]bool{}
	humanID := map[string]hcl.Range{}
	for _, it := range cfg.Items {
		if it.Observed || !lang.IsResourceKind(it.Kind) {
			continue
		}
		key := namedKey(it.Kind, it.Name)
		if prev, dup := b.declRange[key]; dup {
			b.errorf(it.LabelRange, "Duplicate "+string(it.Kind), "%s %q was already declared at %s.", it.Kind, it.Name, prev)
			continue
		}
		b.declRange[key] = it.DeclRange
		n := &Node{Key: key, Kind: it.Kind, Name: it.Name, Origin: OriginDeclared, Attrs: copyAttrs(it.Body.Attrs), Nested: it.Body.Nested, DeclRange: it.DeclRange, failed: it.Body.Failed}

		if id, ok := it.ID(); ok {
			idRange := it.Body.Attrs[lang.AttrID].Range
			if prev, dup := humanID[id]; dup {
				b.errorf(idRange, "Duplicate id", "id %q is already used at %s. One synced resource can have only one name.", id, prev)
			} else {
				humanID[id] = idRange
				n.ID = id
				if obs, found := observedByID[id]; found {
					if !lang.MatchesObserved(it.Kind, obs) {
						b.errorf(idRange, "id kind mismatch", "id %q is a %s in the observed files, but this block is a %s.", id, obs.Kind, it.Kind)
						n.skipParentCheck = true
					} else {
						n.Origin = OriginMerged
						n.Attrs = overlay(obs.Body.Attrs, it.Body.Attrs)
						n.declared = map[string]bool{}
						for k := range it.Body.Attrs {
							n.declared[k] = true
						}
						if len(obs.Body.Nested) > 0 {
							n.Nested = obs.Body.Nested
						}
						merged[id] = true
					}
				}
				b.sc.byID[id] = key
			}
		}
		b.sc.addName(it.Kind, it.Name, key)
		b.sc.nodes[key] = n
		order = append(order, key)
	}

	var obsIDs []string
	for id := range observedByID {
		obsIDs = append(obsIDs, id)
	}
	sort.Strings(obsIDs)
	for _, id := range obsIDs {
		if merged[id] {
			continue
		}
		obs := observedByID[id]
		if _, claimed := humanID[id]; claimed {
			continue // kind mismatch already reported
		}
		key := observedKey(obs.Kind, id)
		b.sc.nodes[key] = &Node{Key: key, Kind: obs.Kind, Name: id, ID: id, Origin: OriginObserved, Attrs: copyAttrs(obs.Body.Attrs), Nested: obs.Body.Nested, DeclRange: obs.DeclRange, failed: obs.Body.Failed}
		b.sc.byID[id] = key
		order = append(order, key)
	}
	return order
}

func copyAttrs(in map[string]lang.Value) map[string]lang.Value {
	out := make(map[string]lang.Value, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func overlay(base, top map[string]lang.Value) map[string]lang.Value {
	out := copyAttrs(base)
	for k, v := range top {
		out[k] = v
	}
	return out
}

// resolveNode resolves every reference of n in sc and sets its parent.
func (b *builder) resolveNode(sc *scope, n *Node) {
	spec, _ := lang.SpecFor(n.Kind)
	n.Refs = map[string][]NodeKey{}
	for _, a := range spec.Attrs {
		v, ok := n.Attrs[a.Name]
		if !ok || (a.Type != lang.TypeRef && a.Type != lang.TypeRefList) {
			continue
		}
		if a.Name == lang.AttrSystem {
			b.resolveSystem(sc, n, v)
			continue
		}
		for _, r := range v.Refs {
			if key, ok := b.resolve(sc, r, a.RefKinds, a.Name); ok {
				n.Refs[a.Name] = append(n.Refs[a.Name], key)
			}
		}
	}
	for _, nb := range n.Nested {
		b.resolveNested(sc, nb, spec.Nested)
	}

	// The first parent attribute that resolved places the node. Hand-written
	// blocks must set only one. On a synced resource named by a person, the
	// parent the person set wins over the synced one (so a resource sync
	// could only list can be moved into its VPC, project or cluster).
	var setAttrs []string
	order := spec.ParentAttrs()
	if n.Origin == OriginMerged {
		var mine, rest []string
		for _, attr := range order {
			if n.declared[attr] {
				mine = append(mine, attr)
			} else {
				rest = append(rest, attr)
			}
		}
		order = append(mine, rest...)
	}
	for _, attr := range order {
		keys := n.Refs[attr]
		if len(keys) != 1 {
			continue
		}
		setAttrs = append(setAttrs, attr)
		if !n.HasParent {
			n.Parent, n.HasParent = keys[0], true
		}
	}
	if len(setAttrs) > 1 && n.Origin == OriginDeclared {
		b.errorf(n.DeclRange, "Too many parents", "%s %q sets %s; set only one, the box it sits in.", n.Kind, n.Name, strings.Join(setAttrs, " and "))
	}
	if spec.ParentRequired && !n.HasParent && !n.skipParentCheck {
		for _, attr := range spec.ParentAttrs() {
			if _, hasRef := n.Attrs[attr]; hasRef || n.failed[attr] {
				return // the reference itself was reported
			}
		}
		first := spec.Parents[0]
		where, how := parentWords(spec)
		if n.Origin == OriginDeclared && n.ID != "" {
			b.warnf(n.DeclRange, "Not placed yet",
				"%s %q has id but no %s, and no observed resource has that ID yet. Run `infrawalk sync`, or set %s.",
				n.Kind, n.Name, first.Attr, how)
			return
		}
		if n.Origin != OriginDeclared {
			b.warnf(n.DeclRange, "Not placed",
				"sync could not tell which %s %s %q is in, so it is shown at account level. Give it a name with id and set %s to place it.",
				first.Kinds[0], n.Kind, n.Name, how)
			return
		}
		b.errorf(n.DeclRange, "Missing "+first.Attr,
			"%s %q must be inside %s: set %s, or set id so the synced resource places it.",
			n.Kind, n.Name, where, how)
	}
}

// parentWords describes where a kind can sit: "a vpc, a project or an
// account" and "vpc = vpc.<name>, project = project.<name> or ...".
func parentWords(spec lang.KindSpec) (string, string) {
	var where, how []string
	for _, p := range spec.Parents {
		for _, k := range p.Kinds {
			where = append(where, article(string(k))+" "+string(k))
			how = append(how, fmt.Sprintf("%s = %s.<name>", p.Attr, k))
		}
	}
	return joinOr(where), joinOr(how)
}

func joinOr(items []string) string {
	if len(items) <= 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

func (b *builder) resolveNested(sc *scope, nb lang.Nested, specs []lang.NestedSpec) {
	for _, s := range specs {
		if s.Type != nb.Type {
			continue
		}
		for _, a := range s.Attrs {
			if v, ok := nb.Body.Attrs[a.Name]; ok && (a.Type == lang.TypeRef || a.Type == lang.TypeRefList) {
				for _, r := range v.Refs {
					b.resolve(sc, r, a.RefKinds, a.Name)
				}
			}
		}
		for _, child := range nb.Body.Nested {
			b.resolveNested(sc, child, s.Nested)
		}
	}
}

func (b *builder) resolveSystem(sc *scope, n *Node, v lang.Value) {
	r := v.Refs[0]
	if r.ByID || r.Kind != lang.KindSystem {
		b.errorf(r.Range, "Invalid system", "system must be a reference like system.store.")
		return
	}
	if !sc.systems[r.Name] {
		b.errorf(r.Range, "Unknown system", "No system named %q.%s", r.Name, lang.DidYouMean(r.Name, keys(sc.systems)))
		return
	}
	n.System, n.HasSystem = r.Name, true
}

// resolve finds the node r points at and checks its kind.
func (b *builder) resolve(sc *scope, r lang.Ref, allowed []lang.Kind, attr string) (NodeKey, bool) {
	var key NodeKey
	if r.ByID {
		k, ok := sc.byID[r.ID]
		if !ok {
			b.warnf(r.Range, "Unknown ID",
				"%s points at %q, which is not in the observed files or any id. It is left out until `infrawalk sync` finds it.", attr, r.ID)
			return "", false
		}
		key = k
	} else {
		if !lang.IsResourceKind(r.Kind) {
			b.errorf(r.Range, "Invalid reference", "%s must point at a resource, not a %s.", attr, r.Kind)
			return "", false
		}
		k, ok := sc.byName[r.Kind][r.Name]
		if !ok {
			b.errorf(r.Range, "Unknown reference", "No %s named %q.%s", r.Kind, r.Name, lang.DidYouMean(r.Name, keys(sc.byName[r.Kind])))
			return "", false
		}
		key = k
	}
	n := sc.nodes[key]
	if len(allowed) > 0 && !kindIn(n.Kind, allowed) {
		b.errorf(r.Range, "Wrong kind of reference", "%s must point at %s, but %s is %s %s.", attr, kindList(allowed), r, article(string(n.Kind)), n.Kind)
		return "", false
	}
	return key, true
}

func (b *builder) edges(sc *scope, items []lang.Item) []Edge {
	var out []Edge
	seen := map[string]hcl.Range{}
	for _, it := range items {
		if it.Kind != lang.KindConnection {
			continue
		}
		id := fmt.Sprintf("%t/%s", it.Observed, it.Name)
		if prev, dup := seen[id]; dup {
			b.errorf(it.LabelRange, "Duplicate connection", "connection %q was already declared at %s.", it.Name, prev)
			continue
		}
		seen[id] = it.DeclRange
		from, okFrom := b.resolveOne(sc, it.Body.Attrs[lang.AttrFrom], lang.AttrFrom)
		to, okTo := b.resolveOne(sc, it.Body.Attrs[lang.AttrTo], lang.AttrTo)
		if !okFrom || !okTo {
			continue
		}
		out = append(out, Edge{
			Name: it.Name, From: from, To: to, Observed: it.Observed,
			Kind: it.Body.Attrs[lang.AttrKind].Str, Via: it.Body.Attrs[lang.AttrVia].Str, Note: it.Body.Attrs[lang.AttrNote].Str,
			Evidence: it.Body.Attrs["evidence"].Str,
		})
	}
	return out
}

func (b *builder) resolveOne(sc *scope, v lang.Value, attr string) (NodeKey, bool) {
	if len(v.Refs) != 1 {
		return "", false // missing required attribute, already reported by HCL
	}
	return b.resolve(sc, v.Refs[0], nil, attr)
}

func (b *builder) notes(cfg *lang.Config) []Note {
	var out []Note
	seen := map[string]hcl.Range{}
	for _, it := range cfg.Items {
		if it.Kind != lang.KindNote {
			continue
		}
		if prev, dup := seen[it.Name]; dup {
			b.errorf(it.LabelRange, "Duplicate note", "note %q was already declared at %s.", it.Name, prev)
			continue
		}
		seen[it.Name] = it.DeclRange
		on, ok := b.resolveOne(b.sc, it.Body.Attrs[lang.AttrOn], lang.AttrOn)
		if !ok {
			continue
		}
		out = append(out, Note{Name: it.Name, On: on, Text: it.Body.Attrs[lang.AttrText].Str})
	}
	return out
}

func (b *builder) targets(cfg *lang.Config) []Target {
	var out []Target
	seen := map[string]hcl.Range{}
	for _, t := range cfg.Targets {
		if prev, dup := seen[t.Name]; dup {
			b.errorf(t.DeclRange, "Duplicate target", "target %q was already declared at %s.", t.Name, prev)
			continue
		}
		seen[t.Name] = t.DeclRange
		out = append(out, b.target(t))
	}
	return out
}

func (b *builder) target(t lang.Target) Target {
	out := Target{Name: t.Name, Title: t.Title}
	for _, r := range t.Remove {
		if key, ok := b.resolve(b.sc, r, nil, lang.AttrRemove); ok {
			out.Removed = append(out.Removed, key)
		}
	}

	ts := b.sc.clone()
	var added []*Node
	for _, it := range t.Items {
		if !lang.IsResourceKind(it.Kind) {
			continue
		}
		if it.Body.Has(lang.AttrID) {
			b.errorf(it.Body.Attrs[lang.AttrID].Range, "id in target", "Resources in a target are planned and do not exist yet, so they cannot have id.")
		}
		key := namedKey(it.Kind, it.Name)
		if _, exists := ts.nodes[key]; exists {
			b.errorf(it.LabelRange, "Already exists", "%s %q already exists in the current state. Use move {} to put it in another box, or pick a new name.", it.Kind, it.Name)
			continue
		}
		n := &Node{Key: key, Kind: it.Kind, Name: it.Name, Origin: OriginDeclared, Attrs: copyAttrs(it.Body.Attrs), Nested: it.Body.Nested, DeclRange: it.DeclRange, failed: it.Body.Failed}
		ts.addName(it.Kind, it.Name, key)
		ts.nodes[key] = n
		added = append(added, n)
	}
	for _, n := range added {
		b.resolveNode(ts, n)
		out.Added = append(out.Added, *n)
	}

	for _, mv := range t.Moves {
		node, ok := b.resolve(b.sc, mv.Resource, nil, lang.AttrRes)
		if !ok {
			continue
		}
		spec, _ := lang.SpecFor(b.sc.nodes[node].Kind)
		if len(spec.Parents) == 0 {
			b.errorf(mv.Resource.Range, "Cannot move", "A %s is a top-level box and cannot be moved.", spec.Kind)
			continue
		}
		if to, ok := b.resolve(ts, mv.To, spec.ParentKinds(), lang.AttrTo); ok {
			out.Moves = append(out.Moves, Move{Node: node, NewParent: to})
		}
	}
	out.Edges = b.edges(ts, t.Items)
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func kindIn(k lang.Kind, list []lang.Kind) bool {
	for _, x := range list {
		if x == k {
			return true
		}
	}
	return false
}

func kindList(list []lang.Kind) string {
	names := make([]string, len(list))
	for i, k := range list {
		names[i] = article(string(k)) + " " + string(k)
	}
	return strings.Join(names, " or ")
}

func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
