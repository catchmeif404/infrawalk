package configinfer

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/model"
)

// MaxConfigs bounds how many --config pairs one run takes.
const MaxConfigs = 64

// Status says how sure a proposed link is.
type Status string

const (
	StatusDefinite Status = "definite"
	StatusReview   Status = "review"
)

// Spec is one owner selector with its explicit config file.
type Spec struct {
	Selector string
	File     string
}

// ParseSpec splits "selector=file". Errors never echo the input.
func ParseSpec(s string) (Spec, error) {
	sel, file, ok := strings.Cut(s, "=")
	sel, file = strings.TrimSpace(sel), strings.TrimSpace(file)
	if !ok || sel == "" || file == "" {
		return Spec{}, errors.New("--config must look like selector=file")
	}
	return Spec{Selector: sel, File: file}, nil
}

// Ref names a map resource in output. Only map data, never config content.
type Ref struct {
	Key   string `json:"key"`
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind"`
}

// Finding is one proposed connection.
type Finding struct {
	Owner  Ref    `json:"owner"`
	Target Ref    `json:"target"`
	Kind   string `json:"kind"`
	Class  Class  `json:"evidence_class"`
	Status Status `json:"status"`
}

// Report is the whole result. It holds counts and map resources only.
type Report struct {
	Configs       int                  `json:"configs"`
	FilesRead     int                  `json:"files_read"`
	FilesSkipped  map[SkipReason]int   `json:"files_skipped"`
	ValuesRead    int                  `json:"values_read"`
	Rejected      map[RejectReason]int `json:"values_rejected"`
	Unmatched     int                  `json:"values_unmatched"`
	AlreadyLinked int                  `json:"already_linked"`
	Definite      int                  `json:"definite"`
	Review        int                  `json:"review"`
	Findings      []Finding            `json:"findings"`
}

var ownerKinds = map[string]bool{"service": true, "function": true}

// Run analyses the named files against the map. It only reads those files.
func Run(m model.Model, specs []Spec) (Report, error) {
	rep := Report{Configs: len(specs), FilesSkipped: map[SkipReason]int{}, Rejected: map[RejectReason]int{}, Findings: []Finding{}}
	if len(specs) == 0 || len(specs) > MaxConfigs {
		return rep, fmt.Errorf("give 1 to %d --config values", MaxConfigs)
	}
	byKey := map[model.NodeKey]model.Node{}
	for _, n := range m.Nodes {
		byKey[n.Key] = n
	}
	owners := make([]model.Node, len(specs))
	for i, sp := range specs {
		n, err := findOwner(m.Nodes, sp.Selector)
		if err != nil {
			return rep, fmt.Errorf("--config #%d: %w", i+1, err)
		}
		owners[i] = n
	}
	linked := map[[3]string]bool{}
	for _, e := range m.Edges {
		linked[[3]string{string(e.From), string(e.To), e.Kind}] = true
	}
	ix := newIndex(m.Nodes)
	found := map[[3]string]*Finding{}

	for i, sp := range specs {
		vals, skip, ok := readConfig(sp.File)
		if !ok {
			rep.FilesSkipped[skip]++
			continue
		}
		rep.FilesRead++
		owner := owners[i]
		for _, v := range vals {
			rep.ValuesRead++
			h, matched, rej := ix.classify(v)
			switch {
			case rej != "":
				rep.Rejected[rej]++
				continue
			case !matched:
				rep.Unmatched++
				continue
			}
			id := [3]string{string(owner.Key), string(h.target), h.kind}
			if linked[id] {
				rep.AlreadyLinked++
				continue
			}
			status := StatusDefinite
			if h.review {
				status = StatusReview
			}
			if f, dup := found[id]; dup {
				if status == StatusDefinite && f.Status == StatusReview {
					f.Status, f.Class = status, h.class
				}
				continue
			}
			found[id] = &Finding{Owner: ref(owner), Target: ref(byKey[h.target]), Kind: h.kind, Class: h.class, Status: status}
		}
	}
	for _, f := range found {
		rep.Findings = append(rep.Findings, *f)
		if f.Status == StatusDefinite {
			rep.Definite++
		} else {
			rep.Review++
		}
	}
	sort.Slice(rep.Findings, func(a, b int) bool {
		x, y := rep.Findings[a], rep.Findings[b]
		if x.Owner.Key != y.Owner.Key {
			return x.Owner.Key < y.Owner.Key
		}
		if x.Target.Key != y.Target.Key {
			return x.Target.Key < y.Target.Key
		}
		return x.Kind < y.Kind
	})
	return rep, nil
}

func ref(n model.Node) Ref {
	return Ref{Key: string(n.Key), ID: n.ID, Title: n.Attrs["title"].Str, Kind: string(n.Kind)}
}

// findOwner resolves an exact key, an exact stable ID, or a unique title,
// among services and functions only.
func findOwner(nodes []model.Node, sel string) (model.Node, error) {
	steps := []func(model.Node) bool{
		func(n model.Node) bool { return string(n.Key) == sel },
		func(n model.Node) bool { return n.ID != "" && n.ID == sel },
		func(n model.Node) bool { return n.Attrs["title"].Str == sel },
	}
	for _, match := range steps {
		var hits []model.Node
		for _, n := range nodes {
			if ownerKinds[string(n.Kind)] && match(n) {
				hits = append(hits, n)
			}
		}
		switch len(hits) {
		case 0:
			continue
		case 1:
			return hits[0], nil
		}
		return model.Node{}, errors.New("owner selector is ambiguous")
	}
	return model.Node{}, errors.New("owner selector matches no service or function")
}
