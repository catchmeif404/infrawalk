package benchmark

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// fingerprintPrefix versions the canonical form hashed by Fingerprint.
const fingerprintPrefix = "v1:"

// maxBaselineBytes bounds the baseline file that is read.
const maxBaselineBytes = 8 << 20

// BaselineReason says why a baseline cannot be used.
type BaselineReason string

const (
	BaselineUnreadable BaselineReason = "is not a readable file"
	BaselineMalformed  BaselineReason = "is not a graded benchmark report in JSON (use the output of a previous `benchmark --reference DIR --format json`)"
	BaselineMismatch   BaselineReason = "was graded against a different reference map"
)

// BaselineError rejects a baseline. It never echoes paths or file contents.
type BaselineError struct{ Reason BaselineReason }

func (e *BaselineError) Error() string { return "baseline " + string(e.Reason) }

// Fingerprint hashes the reference topology only: sorted resource identities
// (kind and ID or key), ancestor identities, and every connection with kind,
// direction and the hosts and flags that shape failure impact. IDs, titles,
// evidence, paths and attribute values never enter the output, which is a
// one-way hash and the same for equal topologies.
func Fingerprint(ref Map) string {
	g := newGraph(ref.Model, interner{})
	var lines []string
	for _, n := range ref.Model.Nodes {
		chain, ok := g.chain(n)
		line := "n|" + identity(n) + "|"
		if ok {
			line += strings.Join(chain, ">")
		} else {
			line += "!"
		}
		lines = append(lines, line)
	}
	for _, e := range ref.Model.Edges {
		from, ok1 := g.byKey[e.From]
		to, ok2 := g.byKey[e.To]
		if !ok1 || !ok2 {
			continue
		}
		lines = append(lines, fmt.Sprintf("e|%s|%s|%s|%s|alb=%t|env=%t", identity(from), identity(to), e.Kind,
			strings.Join(edgeHosts(e, from, to), ","), e.Via == viaALBRule, e.Via == viaEnv))
	}
	slices.Sort(lines)
	lines = slices.Compact(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return fingerprintPrefix + hex.EncodeToString(sum[:])
}

// UnmarshalJSON reads {"num","den","value"} and rejects values that are not a
// consistent ratio, so a malformed baseline cannot yield a score.
func (r *Ratio) UnmarshalJSON(b []byte) error {
	var raw struct {
		Num   *int     `json:"num"`
		Den   *int     `json:"den"`
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(b, &raw); err != nil || raw.Num == nil || raw.Den == nil {
		return errors.New("bad ratio")
	}
	n, d := *raw.Num, *raw.Den
	if n < 0 || d < 0 || n > d {
		return errors.New("bad ratio")
	}
	if d == 0 {
		if raw.Value != nil {
			return errors.New("bad ratio")
		}
	} else if raw.Value == nil || *raw.Value < 0 || *raw.Value > 1 {
		return errors.New("bad ratio")
	}
	*r = Ratio{n, d}
	return nil
}

// Baseline holds the scores of a previous graded report.
type Baseline struct {
	Fingerprint string
	Scores      Scores
}

// Scores are the compared ratios.
type Scores struct {
	Coverage      Ratio `json:"coverage"`
	ConnPrecision Ratio `json:"connection_precision"`
	ConnRecall    Ratio `json:"connection_recall"`
	ConnF1        Ratio `json:"connection_f1"`
	Placement     Ratio `json:"placement"`
	ImpactF1      Ratio `json:"impact_f1"`
}

func scoresOf(a Accuracy) Scores {
	return Scores{a.Resources.Coverage, a.Connections.Precision, a.Connections.Recall, a.Connections.F1, a.Placement, a.Impact.F1}
}

// ReadBaseline parses the JSON of a previous graded report.
func ReadBaseline(path string) (Baseline, error) {
	f, err := os.Open(path)
	if err != nil {
		return Baseline{}, &BaselineError{BaselineUnreadable}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBaselineBytes+1))
	if err != nil || len(data) > maxBaselineBytes {
		return Baseline{}, &BaselineError{BaselineUnreadable}
	}
	return parseBaseline(data)
}

func parseBaseline(data []byte) (Baseline, error) {
	bad := &BaselineError{BaselineMalformed}
	var doc struct {
		Graded      bool   `json:"graded"`
		Fingerprint string `json:"reference_fingerprint"`
		Accuracy    *struct {
			Resources *struct {
				Coverage *Ratio `json:"coverage"`
			} `json:"resources"`
			Connections *struct{ Precision, Recall, F1 *Ratio } `json:"connections"`
			Placement   *Ratio                                  `json:"placement"`
			Impact      *struct {
				F1 *Ratio `json:"f1"`
			} `json:"impact"`
		} `json:"accuracy"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil || dec.More() {
		return Baseline{}, bad
	}
	a := doc.Accuracy
	if !doc.Graded || !strings.HasPrefix(doc.Fingerprint, fingerprintPrefix) || a == nil ||
		a.Resources == nil || a.Resources.Coverage == nil || a.Connections == nil || a.Placement == nil || a.Impact == nil || a.Impact.F1 == nil {
		return Baseline{}, bad
	}
	c := a.Connections
	if c.Precision == nil || c.Recall == nil || c.F1 == nil {
		return Baseline{}, bad
	}
	return Baseline{doc.Fingerprint, Scores{*a.Resources.Coverage, *c.Precision, *c.Recall, *c.F1, *a.Placement, *a.Impact.F1}}, nil
}

// Delta compares one score. Points is defined only when both ratios are.
type Delta struct{ Baseline, Current Ratio }

// Points returns current minus baseline in percentage points.
func (d Delta) Points() (float64, bool) {
	if !d.Baseline.Defined() || !d.Current.Defined() {
		return 0, false
	}
	return (d.Current.fraction() - d.Baseline.fraction()) * 100, true
}

// String renders "+1.2 pp", "-0.5 pp" or "N/A".
func (d Delta) String() string {
	p, ok := d.Points()
	if !ok {
		return "N/A"
	}
	return fmt.Sprintf("%+.1f pp", roundPoints(p))
}

// roundPoints rounds to one decimal and avoids "-0.0".
func roundPoints(p float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(p, 'f', 1, 64), 64)
	if v == 0 {
		return 0
	}
	return v
}

// MarshalJSON writes baseline and current ratios plus delta_pp, the unrounded
// change in percentage points, or null when either side has no value.
func (d Delta) MarshalJSON() ([]byte, error) {
	v := "null"
	if p, ok := d.Points(); ok {
		v = strconv.FormatFloat(p, 'f', -1, 64)
	}
	b, err := json.Marshal(struct {
		Baseline Ratio `json:"baseline"`
		Current  Ratio `json:"current"`
	}{d.Baseline, d.Current})
	if err != nil {
		return nil, err
	}
	return append(b[:len(b)-1], []byte(`,"delta_pp":`+v+"}")...), nil
}

// Comparison is the change from a baseline to the current report.
type Comparison struct {
	Coverage      Delta `json:"coverage"`
	ConnPrecision Delta `json:"connection_precision"`
	ConnRecall    Delta `json:"connection_recall"`
	ConnF1        Delta `json:"connection_f1"`
	Placement     Delta `json:"placement"`
	ImpactF1      Delta `json:"impact_f1"`
}

// Compare checks the baseline belongs to the same reference and diffs scores.
func Compare(base Baseline, fingerprint string, a Accuracy) (Comparison, error) {
	if base.Fingerprint != fingerprint {
		return Comparison{}, &BaselineError{BaselineMismatch}
	}
	b, c := base.Scores, scoresOf(a)
	return Comparison{
		Coverage: Delta{b.Coverage, c.Coverage}, ConnPrecision: Delta{b.ConnPrecision, c.ConnPrecision},
		ConnRecall: Delta{b.ConnRecall, c.ConnRecall}, ConnF1: Delta{b.ConnF1, c.ConnF1},
		Placement: Delta{b.Placement, c.Placement}, ImpactF1: Delta{b.ImpactF1, c.ImpactF1},
	}, nil
}
