// Package plan compares what is written down with what AWS has, the way
// `terraform plan` shows drift: hand-written files against the last sync,
// and (with a refresh) the last sync against AWS now.
package plan

import (
	"fmt"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
)

// Action is what happened to one item.
type Action string

const (
	// ActionAdd: in AWS now, not in the last sync.
	ActionAdd Action = "add"
	// ActionRemove: in the last sync, gone from AWS now.
	ActionRemove Action = "remove"
	// ActionChange: in both, with different values.
	ActionChange Action = "change"
	// ActionMissing: a hand-written block's aws_id is not in the observed files.
	ActionMissing Action = "missing"
	// ActionBroken: a note or connection points at something that is gone.
	ActionBroken Action = "broken"
)

// Symbol is the one-character mark printed before each change.
func (a Action) Symbol() string {
	switch a {
	case ActionAdd:
		return "+"
	case ActionRemove, ActionMissing:
		return "-"
	case ActionChange:
		return "~"
	}
	return "!"
}

// Change is one line of the plan.
type Change struct {
	Action  Action    `json:"action"`
	Kind    lang.Kind `json:"kind"`
	Name    string    `json:"name"`
	AwsID   string    `json:"aws_id,omitempty"`
	Details []string  `json:"details,omitempty"`
}

// Plan is the full comparison.
type Plan struct {
	// Synced is false when there are no observed files at all.
	Synced bool `json:"synced"`
	// Refreshed is true when AWS was read for this plan.
	Refreshed bool `json:"refreshed"`
	// Drift: the last sync against AWS now (only when Refreshed).
	Drift []Change `json:"drift"`
	// Written: hand-written files against the last sync.
	Written []Change `json:"written"`
	// Unnamed lists observed resources no hand-written block names.
	Unnamed []string `json:"unnamed"`
}

// HasChanges reports whether the plan should fail a "nothing changed" check.
func (p Plan) HasChanges() bool { return len(p.Drift) > 0 || len(p.Written) > 0 }

// Counts by action, for the summary line.
func (p Plan) Counts() map[Action]int {
	out := map[Action]int{}
	for _, c := range append(append([]Change{}, p.Drift...), p.Written...) {
		out[c.Action]++
	}
	return out
}

// namer gives each AWS ID the name a reader knows it by.
type namer map[string]string

func newNamer(m model.Model) namer {
	n := namer{}
	for _, node := range m.Nodes {
		if node.AwsID != "" {
			n[node.AwsID] = display(node.Kind, node)
		}
	}
	return n
}

func display(kind lang.Kind, node model.Node) string {
	if node.Origin != model.OriginObserved {
		return string(kind) + "." + node.Name
	}
	if t, ok := node.Attrs[lang.AttrTitle]; ok && t.Str != "" {
		return fmt.Sprintf("%s %q", kind, t.Str)
	}
	return fmt.Sprintf("%s %q", kind, node.AwsID)
}

func (n namer) name(kind lang.Kind, awsID string, title string) string {
	if s, ok := n[awsID]; ok {
		return s
	}
	if title != "" {
		return fmt.Sprintf("%s %q", kind, title)
	}
	return fmt.Sprintf("%s %q", kind, awsID)
}

// Written checks hand-written files against the last sync.
func Written(cfg *lang.Config, m model.Model) Plan {
	p := Plan{}
	for _, it := range cfg.Items {
		if it.Observed {
			p.Synced = true
			break
		}
	}
	if !p.Synced {
		return p
	}

	missing := map[model.NodeKey]bool{}
	known := map[string]bool{}
	for _, node := range m.Nodes {
		if node.AwsID != "" && node.Origin != model.OriginDeclared {
			known[node.AwsID] = true
		}
		switch {
		case node.Origin == model.OriginDeclared && node.AwsID != "":
			missing[node.Key] = true
			p.Written = append(p.Written, Change{Action: ActionMissing, Kind: node.Kind, Name: string(node.Key), AwsID: node.AwsID,
				Details: []string{"aws_id is not in the observed files: deleted, renamed, or in an account or region that is not synced"}})
		case node.Origin == model.OriginObserved:
			p.Unnamed = append(p.Unnamed, display(node.Kind, node))
		}
	}

	for _, n := range m.Notes {
		if missing[n.On] {
			p.Written = append(p.Written, Change{Action: ActionBroken, Kind: lang.KindNote, Name: "note." + n.Name,
				Details: []string{fmt.Sprintf("points at %s, which is gone", n.On)}})
		}
	}
	for _, e := range m.Edges {
		if e.Observed {
			continue
		}
		for _, end := range []model.NodeKey{e.From, e.To} {
			if missing[end] {
				p.Written = append(p.Written, Change{Action: ActionBroken, Kind: lang.KindConnection, Name: "connection." + e.Name,
					Details: []string{fmt.Sprintf("points at %s, which is gone", end)}})
			}
		}
	}
	// References by AWS ID string that resolve to nothing are dropped from
	// the model; find them in the hand-written blocks.
	for _, it := range cfg.Items {
		if it.Observed || (it.Kind != lang.KindNote && it.Kind != lang.KindConnection) {
			continue
		}
		for _, attr := range []string{lang.AttrOn, lang.AttrFrom, lang.AttrTo} {
			for _, r := range it.Body.Attrs[attr].Refs {
				if r.ByAwsID && !known[r.AwsID] {
					p.Written = append(p.Written, Change{Action: ActionBroken, Kind: it.Kind, Name: string(it.Kind) + "." + it.Name, AwsID: r.AwsID,
						Details: []string{fmt.Sprintf("%s points at %q, which is not in the observed files", attr, r.AwsID)}})
				}
			}
		}
	}
	sortChanges(p.Written)
	sort.Strings(p.Unnamed)
	return p
}

// Drift compares the last sync (saved) with a fresh read (fresh). Both hold
// observed items only; names come from the model of the saved state.
func Drift(saved, fresh *lang.Config, m model.Model) []Change {
	names := newNamer(m)
	type key struct {
		kind  lang.Kind
		label string
	}
	index := func(cfg *lang.Config) map[key]lang.Item {
		out := map[key]lang.Item{}
		for _, it := range cfg.Items {
			if it.Observed {
				out[key{it.Kind, it.Name}] = it
			}
		}
		return out
	}
	before, after := index(saved), index(fresh)
	var out []Change
	for k, it := range after {
		if _, ok := before[k]; !ok {
			out = append(out, Change{Action: ActionAdd, Kind: k.kind, Name: names.name(k.kind, k.label, title(it)), AwsID: k.label})
		}
	}
	for k, it := range before {
		now, ok := after[k]
		if !ok {
			out = append(out, Change{Action: ActionRemove, Kind: k.kind, Name: names.name(k.kind, k.label, title(it)), AwsID: k.label})
			continue
		}
		if details := diffBody(it.Body, now.Body); len(details) > 0 {
			out = append(out, Change{Action: ActionChange, Kind: k.kind, Name: names.name(k.kind, k.label, title(it)), AwsID: k.label, Details: details})
		}
	}
	sortChanges(out)
	return out
}

func title(it lang.Item) string { return it.Body.Attrs[lang.AttrTitle].Str }

func diffBody(before, after lang.Body) []string {
	var out []string
	names := map[string]bool{}
	for n := range before.Attrs {
		names[n] = true
	}
	for n := range after.Attrs {
		names[n] = true
	}
	for _, n := range sortedKeys(names) {
		b, inB := before.Attrs[n]
		a, inA := after.Attrs[n]
		bs, as := canon(b, inB), canon(a, inA)
		if bs != as {
			out = append(out, fmt.Sprintf("%s: %s → %s", n, bs, as))
		}
	}
	bLines, aLines := nestedLines(before.Nested, ""), nestedLines(after.Nested, "")
	for _, l := range setDiff(aLines, bLines) {
		out = append(out, "+ "+l)
	}
	for _, l := range setDiff(bLines, aLines) {
		out = append(out, "- "+l)
	}
	return out
}

const absent = "(none)"

// canon renders a value so equal values give equal strings.
func canon(v lang.Value, present bool) string {
	if !present {
		return absent
	}
	switch v.Type {
	case lang.TypeString:
		return fmt.Sprintf("%q", v.Str)
	case lang.TypeBool:
		return fmt.Sprint(v.Bool)
	case lang.TypeNumber:
		return fmt.Sprint(v.Num)
	case lang.TypeStringList:
		q := make([]string, len(v.List))
		for i, s := range v.List {
			q[i] = fmt.Sprintf("%q", s)
		}
		return "[" + strings.Join(q, ", ") + "]"
	case lang.TypeStringMap:
		var parts []string
		for _, k := range sortedKeys(v.Map) {
			parts = append(parts, fmt.Sprintf("%s=%q", k, v.Map[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case lang.TypeRef, lang.TypeRefList:
		parts := make([]string, len(v.Refs))
		for i, r := range v.Refs {
			parts[i] = r.String()
		}
		if v.Type == lang.TypeRef && len(parts) == 1 {
			return parts[0]
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return absent
}

// nestedLines flattens nested blocks to one line each, like
// `inbound { cidr="0.0.0.0/0" ports="443" protocol="tcp" }`.
func nestedLines(ns []lang.Nested, prefix string) []string {
	var out []string
	for _, n := range ns {
		var parts []string
		for _, k := range sortedKeys(n.Body.Attrs) {
			parts = append(parts, k+"="+canon(n.Body.Attrs[k], true))
		}
		line := prefix + n.Type + " { " + strings.Join(parts, " ") + " }"
		out = append(out, line)
		out = append(out, nestedLines(n.Body.Nested, line+" > ")...)
	}
	return out
}

func setDiff(a, b []string) []string {
	in := map[string]int{}
	for _, s := range b {
		in[s]++
	}
	var out []string
	for _, s := range a {
		if in[s] > 0 {
			in[s]--
			continue
		}
		out = append(out, s)
	}
	return out
}

// actionRank puts causes before effects: what changed in AWS, then missing
// names, then the notes and connections they break.
var actionRank = map[Action]int{ActionAdd: 0, ActionRemove: 1, ActionChange: 2, ActionMissing: 3, ActionBroken: 4}

func sortChanges(cs []Change) {
	order := map[lang.Kind]int{}
	for i, s := range lang.Specs {
		order[s.Kind] = i
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Action != cs[j].Action {
			return actionRank[cs[i].Action] < actionRank[cs[j].Action]
		}
		if order[cs[i].Kind] != order[cs[j].Kind] {
			return order[cs[i].Kind] < order[cs[j].Kind]
		}
		return cs[i].Name < cs[j].Name
	})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
