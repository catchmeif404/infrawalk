package benchmark

import (
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/hashicorp/hcl/v2"
)

// Accuracy compares the automatically discovered map with a reference.
type Accuracy struct {
	Resources   ResourceGrade `json:"resources"`
	Connections LinkGrade     `json:"connections"`
	Placement   Ratio         `json:"placement"`
	Impact      LinkGrade     `json:"impact"`
}

// ResourceGrade counts matched (TP), unexpected (FP) and missed (FN) resources.
type ResourceGrade struct {
	TP         int   `json:"tp"`
	FP         int   `json:"fp"`
	FN         int   `json:"fn"`
	Coverage   Ratio `json:"coverage"`
	Unexpected int   `json:"unexpected"`
}

// LinkGrade counts and scores a set comparison.
type LinkGrade struct {
	TP        int   `json:"tp"`
	FP        int   `json:"fp"`
	FN        int   `json:"fn"`
	Precision Ratio `json:"precision"`
	Recall    Ratio `json:"recall"`
	F1        Ratio `json:"f1"`
}

func gradeSets[K comparable](pred, ref map[K]bool) LinkGrade {
	var g LinkGrade
	for k := range pred {
		if ref[k] {
			g.TP++
		} else {
			g.FP++
		}
	}
	for k := range ref {
		if !pred[k] {
			g.FN++
		}
	}
	g.Precision, g.Recall, g.F1 = precision(g.TP, g.FP), recall(g.TP, g.FN), f1(g.TP, g.FP, g.FN)
	return g
}

// discovered rebuilds the candidate from its observed items only, so hand-written
// parents, connections, labels, targets and notes cannot reach the prediction.
// It fails when those items alone do not rebuild cleanly, for example an observed
// edge that only resolves through a hand-written node: no grade is better than a
// wrong one.
func discovered(cand Map) (model.Model, error) {
	cfg := &lang.Config{Dir: cand.Config.Dir, ObservedDir: cand.Config.ObservedDir}
	for _, it := range cand.Config.Items {
		if it.Observed {
			cfg.Items = append(cfg.Items, it)
		}
	}
	m, diags := model.Build(cfg)
	// An observed edge to a hand-written node is only a warning ("Unknown ID")
	// and is dropped, so any warning beyond the ones of the whole map counts.
	e := &UngradableError{}
	for _, d := range diags {
		switch d.Severity {
		case hcl.DiagError:
			e.Errors++
		case hcl.DiagWarning:
			e.Warnings++
		}
	}
	if e.Warnings = max(e.Warnings-cand.Warnings, 0); e.Errors > 0 || e.Warnings > 0 {
		return model.Model{}, e
	}
	return m, nil
}

// identity matches resources by kind and exact ID, or kind and key without ID.
func identity(n model.Node) string {
	if n.ID != "" {
		return string(n.Kind) + "|id|" + n.ID
	}
	return string(n.Kind) + "|key|" + string(n.Key)
}

// interner numbers identities so impact pairs stay small on dense graphs.
// Both graphs of one grade share it, so equal identities get equal numbers.
type interner map[string]int32

func (in interner) id(s string) int32 {
	n, ok := in[s]
	if !ok {
		n = int32(len(in))
		in[s] = n
	}
	return n
}

type graph struct {
	m     model.Model
	byKey map[model.NodeKey]model.Node
	ids   map[string]model.Node
	in    interner
	num   map[model.NodeKey]int32
}

func newGraph(m model.Model, in interner) graph {
	g := graph{m: m, byKey: map[model.NodeKey]model.Node{}, ids: map[string]model.Node{}, in: in, num: map[model.NodeKey]int32{}}
	for _, n := range m.Nodes {
		g.byKey[n.Key] = n
		g.ids[identity(n)] = n
		g.num[n.Key] = in.id(identity(n))
	}
	return g
}

// connections returns unique directed typed links; permissions are excluded.
func (g graph) connections() map[[3]string]bool {
	out := map[[3]string]bool{}
	for _, e := range g.m.Edges {
		from, ok1 := g.byKey[e.From]
		to, ok2 := g.byKey[e.To]
		if e.Kind == kindNetworkAllow || !ok1 || !ok2 {
			continue
		}
		out[[3]string{identity(from), identity(to), e.Kind}] = true
	}
	return out
}

// chain lists the identities of every ancestor, nearest first. ok is false
// when the parents loop or point at nothing.
func (g graph) chain(n model.Node) (chain []string, ok bool) {
	for i := 0; n.HasParent; i++ {
		p, found := g.byKey[n.Parent]
		if !found || i > len(g.byKey) {
			return nil, false
		}
		chain = append(chain, identity(p))
		n = p
	}
	return chain, true
}

// Grade scores the automatically discovered part of cand against ref.
func Grade(cand, ref Map) (Accuracy, error) {
	var a Accuracy
	found, err := discovered(cand)
	if err != nil {
		return a, err
	}
	in := interner{}
	pred, truth := newGraph(found, in), newGraph(ref.Model, in)

	matched := []string{}
	for id := range pred.ids {
		if _, ok := truth.ids[id]; ok {
			matched = append(matched, id)
		} else {
			a.Resources.FP++
		}
	}
	a.Resources.TP = len(matched)
	a.Resources.FN = len(truth.ids) - a.Resources.TP
	a.Resources.Unexpected = a.Resources.FP
	a.Resources.Coverage = recall(a.Resources.TP, a.Resources.FN)

	a.Connections = gradeSets(pred.connections(), truth.connections())

	// Placement: matched resources whose reference has a parent.
	for _, id := range matched {
		want, ok := truth.chain(truth.ids[id])
		if !ok || len(want) == 0 {
			continue
		}
		a.Placement.Den++
		if got, ok := pred.chain(pred.ids[id]); ok && equal(got, want) {
			a.Placement.Num++
		}
	}

	a.Impact = gradeSets(pred.impact(), truth.impact())
	return a, nil
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
