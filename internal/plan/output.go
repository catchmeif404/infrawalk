package plan

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)


// WriteText prints the plan for people.
func WriteText(w io.Writer, p Plan, showUnnamed bool) error {
	var b strings.Builder
	if !p.Synced && !p.Refreshed {
		b.WriteString("Nothing has been synced yet: there are no observed files. Run `infrawalk sync` first.\n")
		_, err := io.WriteString(w, b.String())
		return err
	}
	if p.Refreshed {
		b.WriteString("AWS now, compared with the last sync:\n")
		writeChanges(&b, p.Drift, "  No changes in AWS since the last sync.\n")
		b.WriteString("\n")
	}
	b.WriteString("Hand-written files, compared with the last sync:\n")
	writeChanges(&b, p.Written, "  Every aws_id is found and every note and connection points at something that exists.\n")
	if n := len(p.Unnamed); n > 0 {
		if showUnnamed {
			fmt.Fprintf(&b, "\n%d observed resources have no hand-written name:\n", n)
			for _, u := range p.Unnamed {
				fmt.Fprintf(&b, "  %s\n", u)
			}
		} else {
			fmt.Fprintf(&b, "\n%d observed resources have no hand-written name (--show-unnamed lists them).\n", n)
		}
	}
	c := p.Counts()
	fmt.Fprintf(&b, "\nPlan: %d added, %d removed, %d changed in AWS; %d missing, %d broken in hand-written files.\n",
		c[ActionAdd], c[ActionRemove], c[ActionChange], c[ActionMissing], c[ActionBroken])
	_, err := io.WriteString(w, b.String())
	return err
}

func writeChanges(b *strings.Builder, cs []Change, none string) {
	if len(cs) == 0 {
		b.WriteString(none)
		return
	}
	for _, c := range cs {
		fmt.Fprintf(b, "  %s %s\n", c.Action.Symbol(), c.Name)
		for _, d := range c.Details {
			fmt.Fprintf(b, "      %s\n", d)
		}
	}
}

// WriteJSON prints the plan for CI and MCP.
func WriteJSON(w io.Writer, p Plan) error {
	if p.Drift == nil {
		p.Drift = []Change{}
	}
	if p.Written == nil {
		p.Written = []Change{}
	}
	if p.Unnamed == nil {
		p.Unnamed = []string{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}
