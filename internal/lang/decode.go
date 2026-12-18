package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// envNamePattern is an environment variable name.
var envNamePattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// namePattern is the rule for labels in hand-written files.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Load reads dir/*.iw and the observed directory, and decodes every block.
// A missing observed directory is fine (nothing has been synced yet).
func Load(dir string) (*Config, hcl.Diagnostics) {
	cfg := &Config{Dir: dir, ObservedDir: DefaultObservedDir, Files: map[string]*hcl.File{}}
	parser := hclparse.NewParser()
	var diags hcl.Diagnostics

	human, err := listFiles(dir)
	if err != nil {
		return cfg, diags.Append(&hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Cannot read directory", Detail: err.Error()})
	}
	if len(human) == 0 {
		diags = diags.Append(&hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "No infrawalk files",
			Detail:   fmt.Sprintf("No *%s files found in %s.", FileSuffix, dir),
		})
		return cfg, diags
	}

	d := &decoder{cfg: cfg}
	for _, path := range human {
		f, pd := parser.ParseHCLFile(path)
		diags = append(diags, pd...)
		if f == nil {
			continue
		}
		cfg.Files[path] = f
		diags = append(diags, d.file(f, false)...)
	}

	diags = append(diags, d.observedDir(parser, filepath.Join(dir, cfg.ObservedDir))...)
	return cfg, diags
}

// LoadObserved reads only an observed directory, such as a fresh sync kept in
// a temporary directory for `plan --refresh`.
func LoadObserved(dir string) (*Config, hcl.Diagnostics) {
	cfg := &Config{Dir: dir, Files: map[string]*hcl.File{}}
	d := &decoder{cfg: cfg}
	return cfg, d.observedDir(hclparse.NewParser(), dir)
}

func (d *decoder) observedDir(parser *hclparse.Parser, obsDir string) hcl.Diagnostics {
	var diags hcl.Diagnostics
	observed, err := listFiles(obsDir)
	if err != nil && !os.IsNotExist(err) {
		return diags.Append(&hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Cannot read observed directory", Detail: err.Error()})
	}
	current := make(map[string]bool, len(observed))
	for _, path := range observed {
		current[path] = true
	}
	for _, path := range observed {
		// A sync can write the replacement before removing its legacy snapshot.
		if stem, legacy := strings.CutSuffix(path, LegacyFileSuffix); legacy && current[stem+FileSuffix] {
			continue
		}
		f, pd := parser.ParseHCLFile(path)
		diags = append(diags, pd...)
		if f == nil {
			continue
		}
		d.cfg.Files[path] = f
		diags = append(diags, d.file(f, true)...)
	}
	return diags
}

func listFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && IsMapFile(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

type decoder struct {
	cfg          *Config
	sawInfrawalk bool
}

var topSchema = func() *hcl.BodySchema {
	s := &hcl.BodySchema{}
	for _, k := range Specs {
		s.Blocks = append(s.Blocks, hcl.BlockHeaderSchema{Type: string(k.Kind), LabelNames: []string{"name"}})
	}
	s.Blocks = append(s.Blocks,
		hcl.BlockHeaderSchema{Type: BlockTarget, LabelNames: []string{"name"}},
		hcl.BlockHeaderSchema{Type: BlockSource, LabelNames: []string{"type", "name"}},
		hcl.BlockHeaderSchema{Type: BlockInfrawalk},
		hcl.BlockHeaderSchema{Type: BlockSyncStatus, LabelNames: []string{"source"}},
	)
	return s
}()

// allowedInObserved reports whether sync may write this block type.
func allowedInObserved(blockType string) bool {
	if blockType == BlockSyncStatus {
		return true
	}
	spec, ok := SpecFor(Kind(blockType))
	return ok && spec.Category != CategoryAnnotation
}

func (d *decoder) file(f *hcl.File, observed bool) hcl.Diagnostics {
	content, diags := f.Body.Content(topSchema)
	for _, b := range content.Blocks {
		if observed && !allowedInObserved(b.Type) {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Not allowed in observed file",
				Detail: fmt.Sprintf("%s blocks are written by people. Observed files are written by `infrawalk sync` and hold only "+
					"resources and connections; move this block to a hand-written *%s file.", b.Type, FileSuffix),
				Subject: b.DefRange.Ptr(),
			})
			continue
		}
		switch b.Type {
		case BlockTarget:
			t, td := d.target(b)
			diags = append(diags, td...)
			d.cfg.Targets = append(d.cfg.Targets, t)
		case BlockSource:
			s, sd := d.source(b)
			diags = append(diags, sd...)
			d.cfg.Sources = append(d.cfg.Sources, s)
		case BlockInfrawalk:
			diags = append(diags, d.infrawalk(b)...)
		case BlockSyncStatus:
			diags = append(diags, d.syncStatus(b, observed)...)
		default:
			it, id := d.item(b, observed)
			diags = append(diags, id...)
			d.cfg.Items = append(d.cfg.Items, it)
		}
	}
	return diags
}

func (d *decoder) item(b *hcl.Block, observed bool) (Item, hcl.Diagnostics) {
	kind := Kind(b.Type)
	spec, _ := SpecFor(kind)
	it := Item{Kind: kind, Name: b.Labels[0], Observed: observed, DeclRange: b.DefRange, LabelRange: b.LabelRanges[0]}
	var diags hcl.Diagnostics
	diags = append(diags, checkName(it.Name, kind, observed, it.LabelRange)...)
	body, bd := decodeBody(b.Body, spec.Attrs, spec.Nested, observed)
	diags = append(diags, bd...)
	it.Body = body
	if observed && body.Has(AttrID) {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "id in observed file",
			Detail:   "In observed files the block label is the ID; remove the id attribute.",
			Subject:  body.Attrs[AttrID].Range.Ptr(),
		})
	}
	return it, diags
}

func checkName(name string, kind Kind, observed bool, rng hcl.Range) hcl.Diagnostics {
	if observed {
		if name == "" {
			return hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Empty label", Detail: "An observed block label must be the resource's ID.", Subject: rng.Ptr()}}
		}
		return nil
	}
	if !namePattern.MatchString(name) {
		return hcl.Diagnostics{{
			Severity: hcl.DiagError,
			Summary:  "Invalid name",
			Detail: fmt.Sprintf("%q is not a valid %s name. Use lowercase letters, digits, - and _, starting with a letter or digit. "+
				"To point at a synced resource, keep a short name here and set id.", name, kind),
			Subject: rng.Ptr(),
		}}
	}
	return nil
}

func (d *decoder) target(b *hcl.Block) (Target, hcl.Diagnostics) {
	t := Target{Name: b.Labels[0], DeclRange: b.DefRange}
	diags := checkName(t.Name, Kind(BlockTarget), false, b.LabelRanges[0])

	schema := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: BlockMove}}}
	for _, a := range targetAttrs {
		schema.Attributes = append(schema.Attributes, hcl.AttributeSchema{Name: a.Name, Required: a.Required})
	}
	for _, k := range Specs {
		if k.Category != CategoryAnnotation {
			schema.Blocks = append(schema.Blocks, hcl.BlockHeaderSchema{Type: string(k.Kind), LabelNames: []string{"name"}})
		}
	}
	content, cd := b.Body.Content(schema)
	diags = append(diags, cd...)
	attrs, ad := decodeAttrs(content.Attributes, targetAttrs, false)
	diags = append(diags, ad...)
	t.Title = attrs[AttrTitle].Str
	t.Remove = attrs[AttrRemove].Refs

	for _, nb := range content.Blocks {
		if nb.Type == BlockMove {
			mc, md := nb.Body.Content(attrSchema(moveAttrs))
			diags = append(diags, md...)
			ma, mad := decodeAttrs(mc.Attributes, moveAttrs, false)
			diags = append(diags, mad...)
			if len(ma[AttrRes].Refs) == 1 && len(ma[AttrTo].Refs) == 1 {
				t.Moves = append(t.Moves, Move{Resource: ma[AttrRes].Refs[0], To: ma[AttrTo].Refs[0], Range: nb.DefRange})
			}
			continue
		}
		it, id := d.item(nb, false)
		diags = append(diags, id...)
		t.Items = append(t.Items, it)
	}
	return t, diags
}

func (d *decoder) source(b *hcl.Block) (Source, hcl.Diagnostics) {
	s := Source{Type: b.Labels[0], Name: b.Labels[1], DeclRange: b.DefRange}
	var diags hcl.Diagnostics
	if !sourceTypePattern.MatchString(s.Type) {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Invalid source type",
			Detail: fmt.Sprintf("Source type %q must be %q or a plugin name (lowercase letters, digits and -), "+
				"run as the executable infrawalk-plugin-<type>.", s.Type, SourceTypeAWS),
			Subject: b.LabelRanges[0].Ptr(),
		})
	}
	diags = append(diags, checkName(s.Name, Kind(BlockSource), false, b.LabelRanges[1])...)
	body, bd := decodeBody(b.Body, sourceAttrs, nil, false)
	s.Body = body
	diags = append(diags, bd...)
	if s.Type == SourceTypeAWS && !body.Has(AttrRegions) && !body.Failed[AttrRegions] {
		diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Missing regions",
			Detail: `An "aws" source needs regions, like regions = ["us-east-1"].`, Subject: b.DefRange.Ptr()})
	}
	if v, ok := body.Attrs[AttrToken]; ok && !envNamePattern.MatchString(v.Str) {
		diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Invalid token_env",
			Detail:  "token_env is the NAME of an environment variable that holds the token (like CLOUDFLARE_API_TOKEN), never the token itself.",
			Subject: v.Range.Ptr()})
	}
	return s, diags
}

func (d *decoder) infrawalk(b *hcl.Block) hcl.Diagnostics {
	var diags hcl.Diagnostics
	if d.sawInfrawalk {
		diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Duplicate infrawalk block", Detail: "Only one infrawalk {} block is allowed per directory.", Subject: b.DefRange.Ptr()})
	}
	d.sawInfrawalk = true
	body, bd := decodeBody(b.Body, infrawalkAttrs, nil, false)
	diags = append(diags, bd...)
	d.cfg.Title = body.Attrs[AttrTitle].Str
	d.cfg.Description = body.Attrs[AttrDescription].Str
	d.cfg.BasedOn = body.Attrs[AttrBasedOn].Str
	if v, ok := body.Attrs[AttrObsDir]; ok {
		clean := filepath.Clean(v.Str)
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Invalid observed_dir", Detail: "observed_dir must be a path inside the config directory.", Subject: v.Range.Ptr()})
		} else {
			d.cfg.ObservedDir = clean
		}
	}
	return diags
}

func attrSchema(attrs []AttrSpec) *hcl.BodySchema {
	s := &hcl.BodySchema{}
	for _, a := range attrs {
		s.Attributes = append(s.Attributes, hcl.AttributeSchema{Name: a.Name, Required: a.Required})
	}
	return s
}

func decodeBody(body hcl.Body, attrs []AttrSpec, nested []NestedSpec, observed bool) (Body, hcl.Diagnostics) {
	schema := attrSchema(attrs)
	for _, n := range nested {
		schema.Blocks = append(schema.Blocks, hcl.BlockHeaderSchema{Type: n.Type})
	}
	content, diags := body.Content(schema)
	out := Body{Failed: map[string]bool{}}
	a, ad := decodeAttrs(content.Attributes, attrs, observed)
	diags = append(diags, ad...)
	out.Attrs = a
	for name := range content.Attributes {
		if _, ok := a[name]; !ok {
			out.Failed[name] = true
		}
	}
	for _, b := range content.Blocks {
		for _, n := range nested {
			if n.Type != b.Type {
				continue
			}
			nb, nd := decodeBody(b.Body, n.Attrs, n.Nested, observed)
			diags = append(diags, nd...)
			out.Nested = append(out.Nested, Nested{Type: b.Type, Body: nb, Range: b.DefRange})
		}
	}
	return out, diags
}

func decodeAttrs(attrs hcl.Attributes, specs []AttrSpec, observed bool) (map[string]Value, hcl.Diagnostics) {
	out := map[string]Value{}
	var diags hcl.Diagnostics
	for _, spec := range specs {
		attr, ok := attrs[spec.Name]
		if !ok {
			continue
		}
		v, vd := decodeValue(attr, spec, observed)
		diags = append(diags, vd...)
		if !vd.HasErrors() {
			out[spec.Name] = v
		}
	}
	return out, diags
}

func decodeValue(attr *hcl.Attribute, spec AttrSpec, observed bool) (Value, hcl.Diagnostics) {
	v := Value{Type: spec.Type, Range: attr.Expr.Range()}
	switch spec.Type {
	case TypeRef:
		r, d := decodeRef(attr.Expr, observed)
		if d.HasErrors() {
			return v, d
		}
		v.Refs = []Ref{r}
		return v, d
	case TypeRefList:
		exprs, d := hcl.ExprList(attr.Expr)
		if d.HasErrors() {
			return v, hcl.Diagnostics{{
				Severity: hcl.DiagError, Summary: "Invalid reference list",
				Detail:  fmt.Sprintf("%s must be a list of references, like [%s.a, %s.b].", spec.Name, refExample(spec), refExample(spec)),
				Subject: attr.Expr.Range().Ptr(),
			}}
		}
		var diags hcl.Diagnostics
		for _, e := range exprs {
			r, rd := decodeRef(e, observed)
			diags = append(diags, rd...)
			if !rd.HasErrors() {
				v.Refs = append(v.Refs, r)
			}
		}
		return v, diags
	}

	raw, diags := attr.Expr.Value(nil)
	if diags.HasErrors() {
		return v, diags
	}
	want := ctyType(spec.Type)
	conv, err := convert.Convert(raw, want)
	if err != nil || conv.IsNull() || !conv.IsWhollyKnown() {
		return v, hcl.Diagnostics{{
			Severity: hcl.DiagError,
			Summary:  "Incorrect attribute value type",
			Detail:   fmt.Sprintf("%s must be a %s.", spec.Name, spec.Type),
			Subject:  attr.Expr.Range().Ptr(),
		}}
	}
	switch spec.Type {
	case TypeString:
		v.Str = conv.AsString()
		if len(spec.Enum) > 0 && !contains(spec.Enum, v.Str) {
			return v, hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Invalid value",
				Detail:   fmt.Sprintf("%s must be one of: %s.%s", spec.Name, strings.Join(spec.Enum, ", "), DidYouMean(v.Str, spec.Enum)),
				Subject:  attr.Expr.Range().Ptr(),
			}}
		}
	case TypeBool:
		v.Bool = conv.True()
	case TypeNumber:
		v.Num, _ = conv.AsBigFloat().Float64()
	case TypeStringList:
		for it := conv.ElementIterator(); it.Next(); {
			_, e := it.Element()
			v.List = append(v.List, e.AsString())
		}
	case TypeStringMap:
		v.Map = map[string]string{}
		for k, e := range conv.AsValueMap() {
			v.Map[k] = e.AsString()
		}
	}
	return v, nil
}

func ctyType(t AttrType) cty.Type {
	switch t {
	case TypeBool:
		return cty.Bool
	case TypeNumber:
		return cty.Number
	case TypeStringList:
		return cty.List(cty.String)
	case TypeStringMap:
		return cty.Map(cty.String)
	}
	return cty.String
}

func refExample(spec AttrSpec) string {
	if len(spec.RefKinds) > 0 {
		return string(spec.RefKinds[0])
	}
	return "service"
}

// decodeRef reads kind.name (hand-written files only) or an ID string.
func decodeRef(expr hcl.Expression, observed bool) (Ref, hcl.Diagnostics) {
	rng := expr.Range()
	if trav, d := hcl.AbsTraversalForExpr(expr); !d.HasErrors() {
		if observed {
			return Ref{}, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Reference in observed file", Detail: "Observed files point at other resources by ID string, not kind.name.", Subject: rng.Ptr()}}
		}
		root := trav.RootName()
		if len(trav) != 2 {
			return Ref{}, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Invalid reference", Detail: "A reference is kind.name, like vpc.main.", Subject: rng.Ptr()}}
		}
		step, ok := trav[1].(hcl.TraverseAttr)
		if !ok {
			return Ref{}, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Invalid reference", Detail: "A reference is kind.name, like vpc.main.", Subject: rng.Ptr()}}
		}
		kind := Kind(root)
		if _, known := SpecFor(kind); !known {
			names := ResourceKindNames()
			names = append(names, string(KindSystem))
			return Ref{}, hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Invalid reference",
				Detail:   fmt.Sprintf("%q is not a kind.%s", root, DidYouMean(root, names)),
				Subject:  rng.Ptr(),
			}}
		}
		return Ref{Kind: kind, Name: step.Name, Range: rng}, nil
	}
	raw, d := expr.Value(nil)
	if d.HasErrors() || raw.IsNull() || !raw.IsWhollyKnown() || raw.Type() != cty.String {
		return Ref{}, hcl.Diagnostics{{
			Severity: hcl.DiagError,
			Summary:  "Invalid reference",
			Detail:   `A reference is kind.name (like vpc.main) or an ID string (like "vpc-0a1b2c3d").`,
			Subject:  rng.Ptr(),
		}}
	}
	id := raw.AsString()
	if strings.TrimSpace(id) == "" {
		return Ref{}, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Invalid reference", Detail: "An ID reference cannot be empty.", Subject: rng.Ptr()}}
	}
	return Ref{ByID: true, ID: id, Range: rng}, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// syncStatus reads what a source could not read at the last sync. Every
// skipped part is a warning: the map is missing what that part holds.
func (d *decoder) syncStatus(b *hcl.Block, observed bool) hcl.Diagnostics {
	if !observed {
		return hcl.Diagnostics{{
			Severity: hcl.DiagError,
			Summary:  "sync_status in a hand-written file",
			Detail:   "sync_status blocks are written by `infrawalk sync` in observed files; remove this block.",
			Subject:  b.DefRange.Ptr(),
		}}
	}
	body, diags := decodeBody(b.Body, syncStatusAttrs, nil, true)
	st := SyncStatus{Source: b.Labels[0], Type: body.Attrs[AttrSourceType].Str, Account: body.Attrs[AttrAccount].Str,
		Skipped: body.Attrs[AttrSkipped].List, DeclRange: b.DefRange}
	d.cfg.SyncStatuses = append(d.cfg.SyncStatuses, st)
	if len(st.Skipped) > 0 {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagWarning,
			Summary:  "Incomplete sync",
			Detail: fmt.Sprintf("source %s %q could not read %d part(s) at the last sync, so the map is missing what they hold: %s. "+
				"Give the credentials read access to them and run `infrawalk sync` again.", st.Type, st.Source, len(st.Skipped), strings.Join(st.Skipped, "; ")),
			Subject: b.DefRange.Ptr(),
		})
	}
	return diags
}
