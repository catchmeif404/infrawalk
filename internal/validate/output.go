package validate

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	"github.com/hashicorp/hcl/v2"
)

// Format is an output format of the validate command.
type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
)

// Formats lists the supported formats.
var Formats = []Format{FormatText, FormatJSON}

// Severity names in JSON output.
const (
	severityError   = "error"
	severityWarning = "warning"
)

// WriteText prints diagnostics with source snippets, then a summary line.
func WriteText(w io.Writer, res Result, width uint, color bool) error {
	files := map[string]*hcl.File{}
	for name, f := range res.Config.Files {
		files[name] = f
	}
	dw := hcl.NewDiagnosticTextWriter(w, files, width, color)
	if err := dw.WriteDiagnostics(res.Diags); err != nil {
		return err
	}
	if res.Diags.HasErrors() {
		_, err := fmt.Fprintf(w, "\n%d error(s), %d warning(s).\n", countSeverity(res.Diags, hcl.DiagError), countSeverity(res.Diags, hcl.DiagWarning))
		return err
	}
	c := res.Model.Count()
	_, err := fmt.Fprintf(w, "Valid: %d resources (%d observed only, %d named and synced, %d hand-written only), %d connections, %d systems, %d notes, %d targets.\n",
		c.Nodes, c.Observed, c.Merged, c.Declared, c.Edges, c.Systems, c.Notes, c.Targets)
	return err
}

type jsonPos struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

type jsonRange struct {
	Filename string  `json:"filename"`
	Start    jsonPos `json:"start"`
	End      jsonPos `json:"end"`
}

type jsonDiag struct {
	Severity string     `json:"severity"`
	Summary  string     `json:"summary"`
	Detail   string     `json:"detail"`
	Range    *jsonRange `json:"range,omitempty"`
}

type jsonOut struct {
	Valid       bool       `json:"valid"`
	ErrorCount  int        `json:"error_count"`
	WarnCount   int        `json:"warning_count"`
	Diagnostics []jsonDiag `json:"diagnostics"`
}

// WriteJSON prints diagnostics for CI and MCP. File names are relative to base.
func WriteJSON(w io.Writer, res Result, base string) error {
	out := jsonOut{
		Valid:       !res.Diags.HasErrors(),
		ErrorCount:  countSeverity(res.Diags, hcl.DiagError),
		WarnCount:   countSeverity(res.Diags, hcl.DiagWarning),
		Diagnostics: []jsonDiag{},
	}
	for _, d := range res.Diags {
		jd := jsonDiag{Severity: severityError, Summary: d.Summary, Detail: d.Detail}
		if d.Severity == hcl.DiagWarning {
			jd.Severity = severityWarning
		}
		if d.Subject != nil {
			name := d.Subject.Filename
			if rel, err := filepath.Rel(base, name); err == nil {
				name = rel
			}
			jd.Range = &jsonRange{
				Filename: name,
				Start:    jsonPos{Line: d.Subject.Start.Line, Column: d.Subject.Start.Column},
				End:      jsonPos{Line: d.Subject.End.Line, Column: d.Subject.End.Column},
			}
		}
		out.Diagnostics = append(out.Diagnostics, jd)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func countSeverity(diags hcl.Diagnostics, s hcl.DiagnosticSeverity) int {
	n := 0
	for _, d := range diags {
		if d.Severity == s {
			n++
		}
	}
	return n
}
