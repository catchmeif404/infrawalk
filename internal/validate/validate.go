// Package validate runs every static check on a config directory:
// syntax, schema, references, parents, targets and secret values.
package validate

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/secrets"
	"github.com/hashicorp/hcl/v2"
)

// Result is the outcome of Run.
type Result struct {
	Config *lang.Config
	Model  model.Model
	Diags  hcl.Diagnostics
}

// Run loads dir and checks it.
func Run(dir string) Result {
	cfg, diags := lang.Load(dir)
	res := Result{Config: cfg}
	if len(cfg.Items) > 0 || len(cfg.Targets) > 0 {
		m, md := model.Build(cfg)
		res.Model = m
		diags = append(diags, md...)
	}
	diags = append(diags, scanSecrets(cfg)...)
	// A work space is a drawing: it never reads a cloud (docs/SPACES.md).
	if abs, err := filepath.Abs(dir); err == nil && filepath.Base(filepath.Dir(abs)) == lang.SpacesDir {
		for _, s := range cfg.Sources {
			diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Source in a work space",
				Detail: "Work spaces are drawn by hand and never synced; keep source blocks in the map folder.", Subject: s.DeclRange.Ptr()})
		}
	}
	res.Diags = sortDiags(diags)
	return res
}

// scanSecrets checks every string in cfg. The diagnostic names the place but
// has no Subject, so printers do not echo the line that holds the secret.
func scanSecrets(cfg *lang.Config) hcl.Diagnostics {
	var diags hcl.Diagnostics
	check := func(s string, rng hcl.Range) {
		for _, f := range secrets.Find(s) {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Secret value",
				Detail: fmt.Sprintf("%s:%d,%d holds what looks like a %s. infrawalk files keep names only; remove the value "+
					"(and rotate it if it was ever committed).", rng.Filename, rng.Start.Line, rng.Start.Column, f.Rule),
			})
		}
	}
	var walkBody func(b lang.Body)
	walkBody = func(b lang.Body) {
		for _, v := range b.Attrs {
			check(v.Str, v.Range)
			for _, s := range v.List {
				check(s, v.Range)
			}
			for k, s := range v.Map {
				check(k, v.Range)
				check(s, v.Range)
			}
			for _, r := range v.Refs {
				if r.ByID {
					check(r.ID, r.Range)
				}
			}
		}
		for _, n := range b.Nested {
			walkBody(n.Body)
		}
	}
	walkItem := func(it lang.Item) {
		check(it.Name, it.LabelRange)
		walkBody(it.Body)
	}
	for _, it := range cfg.Items {
		walkItem(it)
	}
	for _, t := range cfg.Targets {
		check(t.Title, t.DeclRange)
		for _, it := range t.Items {
			walkItem(it)
		}
	}
	for _, s := range cfg.Sources {
		walkBody(s.Body)
	}
	return diags
}

// sortDiags orders diagnostics by file and position so output is stable.
func sortDiags(diags hcl.Diagnostics) hcl.Diagnostics {
	sort.SliceStable(diags, func(i, j int) bool {
		a, b := diags[i].Subject, diags[j].Subject
		switch {
		case a == nil && b == nil:
			return false
		case a == nil:
			return false
		case b == nil:
			return true
		case a.Filename != b.Filename:
			return a.Filename < b.Filename
		default:
			return a.Start.Byte < b.Start.Byte
		}
	})
	return diags
}
