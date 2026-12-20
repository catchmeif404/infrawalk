package benchmark

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteJSON writes the report as indented JSON with a stable field order.
func WriteJSON(w io.Writer, r Report) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// WriteText writes the report for people. Only counts and percentages appear.
func WriteText(w io.Writer, r Report) error {
	p := &printer{w: w}
	p.local("Candidate (local diagnostic)", r.Candidate)
	if !r.Graded {
		p.line("")
		p.line("Accuracy: not graded. No accuracy is reported without --reference.")
		return p.err
	}
	p.line("")
	p.local("Reference (local diagnostic)", r.Reference)
	a := r.Accuracy
	p.line("")
	p.line("Accuracy (automatically discovered map only, hand-written parts left out)")
	p.line("  resources:   TP %d  FP %d  FN %d", a.Resources.TP, a.Resources.FP, a.Resources.FN)
	p.line("    coverage:    %s", a.Resources.Coverage)
	p.line("    unexpected:  %d", a.Resources.Unexpected)
	p.grade("connections (network_allow excluded):", a.Connections)
	p.line("  placement (matched resources with an expected parent, full ancestor chain)")
	p.line("    exact:       %s", a.Placement)
	p.grade("impact (runtime links, distinct failed/affected pairs):", a.Impact)
	if r.Compared {
		c := r.Comparison
		p.line("")
		p.line("Change from baseline (percentage points, same reference)")
		for _, row := range []struct {
			name string
			d    Delta
		}{{"coverage", c.Coverage}, {"connection precision", c.ConnPrecision}, {"connection recall", c.ConnRecall},
			{"connection F1", c.ConnF1}, {"placement", c.Placement}, {"impact F1", c.ImpactF1}} {
			p.line("  %-21s %s", row.name+":", row.d)
		}
	}
	if !r.Candidate.Complete || !r.Reference.Complete {
		p.line("")
		p.line("Note: incomplete source coverage; scores describe only what was read.")
		p.line("      Missing counts declared sources with no observed account of their provider; it is an estimate, not an authoritative check.")
	}
	return p.err
}

type printer struct {
	w   io.Writer
	err error
}

func (p *printer) line(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format+"\n", args...)
	}
}

func (p *printer) local(title string, l Local) {
	p.line("%s", title)
	p.line("  resources automated:   %s (observed %d, merged %d, hand-written only %d)",
		l.Resources.Automated, l.Resources.Observed, l.Resources.Merged, l.Resources.Declared)
	p.line("  connections automated: %s (network_allow excluded)", l.Connections)
	p.line("  permissions automated: %s (network_allow, reported separately)", l.Permissions)
	p.line("  sources: declared %d, incomplete %d (skipped items %d), missing %d (estimate, lower bound)",
		l.Sources.Declared, l.Sources.Incomplete, l.Sources.Skipped, l.Sources.Missing)
	if l.Complete {
		p.line("  coverage: no gaps recorded (not a check that everything was read)")
	} else {
		p.line("  coverage: INCOMPLETE")
	}
}

func (p *printer) grade(title string, g LinkGrade) {
	p.line("  %s", title)
	p.line("    TP %d  FP %d  FN %d", g.TP, g.FP, g.FN)
	p.line("    precision:   %s", g.Precision)
	p.line("    recall:      %s", g.Recall)
	p.line("    F1:          %s", g.F1)
}
