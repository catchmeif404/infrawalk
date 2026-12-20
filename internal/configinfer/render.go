package configinfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

// Safe constant notes for proposed blocks.
const (
	noteDefinite = "Proposed by infrawalk infer from explicit local config; inspect before use."
	noteReview   = "Proposed by infrawalk infer from a hostname-only match; review before use."
)

// WriteJSON prints the report. It holds counts and map resources only.
func WriteJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteText prints a short human summary.
func WriteText(w io.Writer, r Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "config files: %d named, %d read, %d skipped%s\n", r.Configs, r.FilesRead, sum(r.FilesSkipped), counts(r.FilesSkipped))
	fmt.Fprintf(&b, "values: %d read, %d rejected%s, %d without a known resource, %d already linked\n",
		r.ValuesRead, sumR(r.Rejected), countsR(r.Rejected), r.Unmatched, r.AlreadyLinked)
	fmt.Fprintf(&b, "proposed connections: %d (definite %d, review %d)\n", len(r.Findings), r.Definite, r.Review)
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "  %-8s %-4s %s -> %s  evidence=%s\n", strings.ToUpper(string(f.Status)), f.Kind, label(f.Owner), label(f.Target), f.Class)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func label(r Ref) string {
	s := fmt.Sprintf("%s %q", r.Kind, r.Title)
	if r.Title == "" {
		s = r.Kind
	}
	if r.ID != "" {
		s += fmt.Sprintf(" (%q)", r.ID)
	} else {
		s += fmt.Sprintf(" (%q)", r.Key)
	}
	return s
}

func sum(m map[SkipReason]int) (n int) {
	for _, c := range m {
		n += c
	}
	return n
}

func sumR(m map[RejectReason]int) (n int) {
	for _, c := range m {
		n += c
	}
	return n
}

func counts(m map[SkipReason]int) string {
	var p []string
	for k, c := range m {
		p = append(p, fmt.Sprintf("%s=%d", k, c))
	}
	return paren(p)
}

func countsR(m map[RejectReason]int) string {
	var p []string
	for k, c := range m {
		p = append(p, fmt.Sprintf("%s=%d", k, c))
	}
	return paren(p)
}

func paren(p []string) string {
	if len(p) == 0 {
		return ""
	}
	sort.Strings(p)
	return " (" + strings.Join(p, ", ") + ")"
}

var traversalRe = regexp.MustCompile(`^[a-z_]+\.[a-z0-9][a-z0-9_-]*$`)

// hclRef writes a node as a traversal when it is hand-named, else as its ID.
func hclRef(r Ref) string {
	if traversalRe.MatchString(r.Key) {
		return r.Key
	}
	return hclString(r.ID)
}

func hclString(s string) string {
	return strings.TrimSpace(string(hclwrite.TokensForValue(cty.StringVal(s)).Bytes()))
}

// WriteHCL prints proposed hand-written connection blocks for inspection.
// Review items are commented out. Nothing is written to a map.
func WriteHCL(w io.Writer, r Report) error {
	var b strings.Builder
	b.WriteString("# Proposed by infrawalk infer. Inspect, then copy what you accept into a hand-written .iw file.\n")
	for _, f := range r.Findings {
		sum := sha256.Sum256([]byte(f.Owner.Key + "|" + f.Target.Key + "|" + f.Kind))
		note := noteDefinite
		prefix := ""
		if f.Status == StatusReview {
			note, prefix = noteReview, "# "
		}
		lines := []string{
			fmt.Sprintf("connection %s {", hclString("config-"+hex.EncodeToString(sum[:5]))),
			"  from = " + hclRef(f.Owner),
			"  to   = " + hclRef(f.Target),
			"  kind = " + hclString(f.Kind),
			`  via  = "manual"`,
			"  note = " + hclString(note),
			"}",
		}
		b.WriteString("\n")
		for _, l := range lines {
			b.WriteString(prefix + l + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
