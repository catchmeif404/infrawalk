// Package benchmark measures how much of a map infrawalk found by itself
// (local diagnostic) and, with a reference map, how right that discovery was.
// It reads only the two map directories through validate.Run. Reports hold
// counts and ratios, never resource names, IDs or values.
package benchmark

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/hashicorp/hcl/v2"
)

// Connection kinds and vias the benchmark treats specially.
const (
	kindNetworkAllow = "network_allow"
	kindDeploy       = "deploy"
	kindDNS          = "dns"
	kindSecret       = "secret"
	kindQueue        = "queue"
	viaALBRule       = "alb_rule"
	viaEnv           = "env"
)

// Role names which input an error is about.
type Role string

const (
	RoleCandidate Role = "candidate"
	RoleReference Role = "reference"
)

// UngradableError says the automatically discovered part of the candidate
// cannot be rebuilt on its own, so no reference grade is possible. It holds
// counts only.
type UngradableError struct{ Errors, Warnings int }

func (e *UngradableError) Error() string {
	return fmt.Sprintf("candidate cannot be graded: its observed items alone rebuild with %d error(s) and %d new warning(s), for example an observed connection that needs a hand-written resource; run `infrawalk validate` on it and fix the observed files", e.Errors, e.Warnings)
}

// InvalidError says a map cannot be graded. It never echoes paths or values.
type InvalidError struct {
	Role       Role
	Errors     int
	Warnings   int
	Unreadable bool
}

func (e *InvalidError) Error() string {
	if e.Unreadable {
		return fmt.Sprintf("%s is not a readable directory", e.Role)
	}
	return fmt.Sprintf("%s map is invalid (%d error(s), %d warning(s)); run `infrawalk validate` on it for details", e.Role, e.Errors, e.Warnings)
}

// Map is a validated map directory.
type Map struct {
	Config *lang.Config
	Model  model.Model
	// Warnings counts the warnings of the whole map.
	Warnings int
}

// Load validates dir like `infrawalk validate` and fails on any error.
func Load(dir string, role Role) (Map, error) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return Map{}, &InvalidError{Role: role, Unreadable: true}
	}
	res := validate.Run(dir)
	e := &InvalidError{Role: role}
	for _, d := range res.Diags {
		switch d.Severity {
		case hcl.DiagError:
			e.Errors++
		case hcl.DiagWarning:
			e.Warnings++
		}
	}
	if res.Diags.HasErrors() {
		return Map{}, e
	}
	return Map{Config: res.Config, Model: res.Model, Warnings: e.Warnings}, nil
}

// Ratio is a fraction. With a zero denominator it has no value.
type Ratio struct{ Num, Den int }

// Defined reports whether the ratio has a value.
func (r Ratio) Defined() bool { return r.Den > 0 }

func (r Ratio) fraction() float64 { return float64(r.Num) / float64(r.Den) }

// String renders "N/A" or "num/den = 77.8%".
func (r Ratio) String() string {
	if !r.Defined() {
		return "N/A"
	}
	return fmt.Sprintf("%d/%d = %s%%", r.Num, r.Den, strconv.FormatFloat(r.fraction()*100, 'f', 1, 64))
}

// MarshalJSON writes {"num","den","value"}; value is the unrounded fraction
// in [0,1], or null when den is 0.
func (r Ratio) MarshalJSON() ([]byte, error) {
	v := "null"
	if r.Defined() {
		v = strconv.FormatFloat(r.fraction(), 'f', -1, 64)
	}
	return []byte(fmt.Sprintf(`{"num":%d,"den":%d,"value":%s}`, r.Num, r.Den, v)), nil
}

func precision(tp, fp int) Ratio { return Ratio{tp, tp + fp} }
func recall(tp, fn int) Ratio    { return Ratio{tp, tp + fn} }
func f1(tp, fp, fn int) Ratio    { return Ratio{2 * tp, 2*tp + fp + fn} }

// Local is the diagnostic that needs no reference.
type Local struct {
	Resources   ResourceStats `json:"resources"`
	Connections Ratio         `json:"connections_automated"`
	Permissions Ratio         `json:"permissions_automated"`
	Sources     SourceStats   `json:"sources"`
	Complete    bool          `json:"complete"`
}

// ResourceStats counts resources by origin.
type ResourceStats struct {
	Total     int   `json:"total"`
	Observed  int   `json:"observed"`
	Merged    int   `json:"merged"`
	Declared  int   `json:"declared"`
	Automated Ratio `json:"automated"`
}

// SourceStats counts sources that did not give the whole picture. Missing is
// an estimate and a lower bound: a declared source whose provider has no
// observed account. It does not check that every account or region was read.
type SourceStats struct {
	Declared   int `json:"declared"`
	Incomplete int `json:"incomplete"`
	Skipped    int `json:"skipped_items"`
	Missing    int `json:"missing"`
}

// Diagnose computes the local diagnostic of m.
func Diagnose(m Map) Local {
	c := m.Model.Count()
	l := Local{Resources: ResourceStats{
		Total: c.Nodes, Observed: c.Observed, Merged: c.Merged, Declared: c.Declared,
		Automated: Ratio{c.Observed + c.Merged, c.Nodes},
	}}

	type pair struct{ from, to model.NodeKey }
	type triple struct {
		pair
		kind string
	}
	conn := map[triple]bool{} // value: found by sync
	perm := map[pair]bool{}
	for _, e := range m.Model.Edges {
		if e.Kind == kindNetworkAllow {
			p := pair{e.From, e.To}
			perm[p] = perm[p] || e.Observed
			continue
		}
		t := triple{pair{e.From, e.To}, e.Kind}
		conn[t] = conn[t] || e.Observed
	}
	l.Connections = autoRatio(conn)
	l.Permissions = autoRatio(perm)

	l.Sources.Declared = len(m.Config.Sources)
	// A source may be reported twice; count each source and skipped item once.
	type source struct{ name, typ string }
	skipped := map[source]map[string]bool{}
	for _, g := range m.Model.Gaps {
		k := source{g.Source, g.Type}
		if skipped[k] == nil {
			skipped[k] = map[string]bool{}
		}
		for _, item := range g.Skipped {
			skipped[k][item] = true
		}
	}
	l.Sources.Incomplete = len(skipped)
	for _, items := range skipped {
		l.Sources.Skipped += len(items)
	}
	// An account without a provider attribute belongs to AWS.
	read := map[string]bool{}
	for _, n := range m.Model.Nodes {
		if n.Kind == lang.KindAccount && n.Origin != model.OriginDeclared {
			p := n.Attrs[lang.AttrProv].Str
			if p == "" {
				p = lang.ProviderAWS
			}
			read[p] = true
		}
	}
	for _, src := range m.Config.Sources {
		if !read[src.Type] {
			l.Sources.Missing++
		}
	}
	l.Complete = l.Sources.Incomplete == 0 && l.Sources.Missing == 0
	return l
}

func autoRatio[K comparable](set map[K]bool) Ratio {
	r := Ratio{Den: len(set)}
	for _, auto := range set {
		if auto {
			r.Num++
		}
	}
	return r
}

// Report is the result of one benchmark run.
type Report struct {
	// Version is the CLI version, when known.
	Version   string
	Candidate Local
	// Graded is true when a reference was given; Reference, Fingerprint and
	// Accuracy are only meaningful then.
	Graded      bool
	Reference   Local
	Fingerprint string
	Accuracy    Accuracy
	// Compared is true when a baseline was given; Comparison is only meaningful then.
	Compared   bool
	Comparison Comparison
}

// MarshalJSON writes null for reference and accuracy when not graded.
func (r Report) MarshalJSON() ([]byte, error) {
	ref, acc := json.RawMessage("null"), json.RawMessage("null")
	var cmp json.RawMessage
	var err error
	if r.Graded {
		if ref, err = json.Marshal(r.Reference); err != nil {
			return nil, err
		}
		if acc, err = json.Marshal(r.Accuracy); err != nil {
			return nil, err
		}
	}
	if r.Compared {
		if cmp, err = json.Marshal(r.Comparison); err != nil {
			return nil, err
		}
	}
	return json.Marshal(struct {
		Version     string          `json:"cli_version,omitempty"`
		Graded      bool            `json:"graded"`
		Fingerprint string          `json:"reference_fingerprint,omitempty"`
		Candidate   Local           `json:"candidate"`
		Reference   json.RawMessage `json:"reference"`
		Accuracy    json.RawMessage `json:"accuracy"`
		Comparison  json.RawMessage `json:"comparison,omitempty"`
	}{r.Version, r.Graded, r.Fingerprint, r.Candidate, ref, acc, cmp})
}

// Options are the optional inputs of a run.
type Options struct {
	// Version is the CLI version to record; empty when unknown.
	Version string
	// BaselinePath is a previous graded JSON report to compare with. It needs a reference.
	BaselinePath string
}

// Run loads the candidate (and the reference when refDir is not empty).
func Run(candDir, refDir string) (Report, error) { return RunWith(candDir, refDir, Options{}) }

// RunWith is Run with a version and an optional baseline comparison.
func RunWith(candDir, refDir string, opt Options) (Report, error) {
	cand, err := Load(candDir, RoleCandidate)
	if err != nil {
		return Report{}, err
	}
	rep := Report{Version: opt.Version, Candidate: Diagnose(cand)}
	if refDir == "" {
		return rep, nil
	}
	ref, err := Load(refDir, RoleReference)
	if err != nil {
		return Report{}, err
	}
	var base Baseline
	if opt.BaselinePath != "" {
		if base, err = ReadBaseline(opt.BaselinePath); err != nil {
			return Report{}, err
		}
	}
	rep.Graded = true
	rep.Reference = Diagnose(ref)
	rep.Fingerprint = Fingerprint(ref)
	if rep.Accuracy, err = Grade(cand, ref); err != nil {
		return Report{}, err
	}
	if opt.BaselinePath != "" {
		if rep.Comparison, err = Compare(base, rep.Fingerprint, rep.Accuracy); err != nil {
			return Report{}, err
		}
		rep.Compared = true
	}
	return rep, nil
}
