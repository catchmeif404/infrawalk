package edit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

// The operations below are what the MCP tools and the viewer's edit mode do.
// Both call them, so an edit made on the page and one made by an AI are
// written the same way.

// RefPattern is a kind.name reference.
var RefPattern = regexp.MustCompile(`^[a-z_]+\.[a-z0-9][a-z0-9_-]*$`)

// ViaManual marks a connection a person or an AI wrote, not one sync inferred.
const ViaManual = "manual"

// Annotate names a synced resource and may set its title, system and box.
type Annotate struct {
	ID     string
	Name   string
	Title  string
	System string
	// In is the box to place it in: a reference like vpc.main or a synced ID.
	In   string
	File string
}

// Note adds or replaces a note on a resource.
type Note struct {
	Name string
	// On is a reference like service.api, or an ID.
	On   string
	Text string
	File string
}

// Connect adds a hand-written connection.
type Connect struct {
	From, To string
	Kind     string
	// Note is the evidence: file and setting name, never a secret value.
	Note string
	// Name defaults to one made from the two ends.
	Name string
	File string
	// Target puts the connection inside target "<Target>" (a plan).
	Target string
}

// Move adds a move to a target: Resource goes to box To in that plan.
type Move struct {
	Target   string
	Resource string
	To       string
}

// DoAnnotate creates or updates the hand-written block for a synced resource.
func DoAnnotate(dir string, in Annotate) (Result, Upsert, error) {
	res := validate.Run(dir)
	var kind lang.Kind
	for _, n := range res.Model.Nodes {
		if n.ID == in.ID {
			kind = n.Kind
		}
	}
	if kind == "" {
		return Result{}, Upsert{}, fmt.Errorf("no synced resource has id %q; run sync or check list_resources", in.ID)
	}
	set := map[string]string{lang.AttrID: Quote(in.ID)}
	if in.Title != "" {
		set[lang.AttrTitle] = Quote(in.Title)
	}
	if in.System != "" {
		set[lang.AttrSystem] = "system." + in.System
	}
	var unset []string
	if in.In != "" {
		attr, expr, err := placement(res.Model.Nodes, kind, in.In)
		if err != nil {
			return Result{}, Upsert{}, err
		}
		set[attr] = expr
		unset = otherParents(kind, attr)
	}
	// An existing block for this id keeps its name.
	labels := []string{in.Name}
	for _, it := range res.Config.Items {
		if id, ok := it.ID(); ok && !it.Observed && id == in.ID {
			labels = []string{it.Name}
		}
	}
	u := Upsert{BlockType: string(kind), Labels: labels, Set: set, Unset: unset, File: in.File}
	r, err := Apply(dir, u)
	return r, u, err
}

// DoNote writes a note block.
func DoNote(dir string, in Note) (Result, Upsert, error) {
	u := Upsert{BlockType: string(lang.KindNote), Labels: []string{in.Name},
		Set: map[string]string{lang.AttrOn: RefExpr(in.On), lang.AttrText: Quote(in.Text)}, File: in.File}
	r, err := Apply(dir, u)
	return r, u, err
}

// DoConnect writes a connection with via = "manual".
func DoConnect(dir string, in Connect) (Result, Upsert, error) {
	if !slices.Contains(lang.ConnectionKinds, in.Kind) {
		return Result{}, Upsert{}, fmt.Errorf("kind %q is not one of %s", in.Kind, strings.Join(lang.ConnectionKinds, ", "))
	}
	name := in.Name
	if name == "" {
		// An ID end is named by its title: cdn_to_demo_alb, not cdn_to_0f1e2d3c4b5a6978.
		titles := map[string]string{}
		for _, n := range validate.Run(dir).Model.Nodes {
			if n.ID != "" {
				titles[n.ID] = view.Title(n)
			}
		}
		end := func(ref string) string {
			if t, ok := titles[ref]; ok && !RefPattern.MatchString(ref) {
				return LabelPart(t)
			}
			return LabelPart(ref)
		}
		name = end(in.From) + "_to_" + end(in.To)
	}
	set := map[string]string{
		lang.AttrFrom: RefExpr(in.From), lang.AttrTo: RefExpr(in.To),
		lang.AttrKind: Quote(in.Kind), lang.AttrVia: Quote(ViaManual),
	}
	if in.Note != "" {
		set[lang.AttrNote] = Quote(in.Note)
	}
	u := Upsert{BlockType: string(lang.KindConnection), Labels: []string{name}, Target: in.Target, Set: set, File: in.File}
	r, err := Apply(dir, u)
	return r, u, err
}

// DoMove adds a move block to a target.
func DoMove(dir string, in Move) (Result, Upsert, error) {
	u := Upsert{BlockType: lang.BlockMove, Target: in.Target,
		Set: map[string]string{lang.AttrRes: RefExpr(in.Resource), lang.AttrTo: RefExpr(in.To)}}
	r, err := Apply(dir, u)
	return r, u, err
}

// placement finds the box `in` names (a key like vpc.main or a synced ID) and
// returns the parent attribute a resource of kind sets to sit in it.
func placement(nodes []model.Node, kind lang.Kind, in string) (string, string, error) {
	for _, n := range nodes {
		if string(n.Key) != in && n.ID != in {
			continue
		}
		spec, _ := lang.SpecFor(kind)
		attr, ok := spec.ParentAttrFor(n.Kind)
		if !ok {
			var kinds []string
			for _, k := range spec.ParentKinds() {
				kinds = append(kinds, string(k))
			}
			return "", "", fmt.Errorf("a %s cannot sit in a %s; it can sit in: %s", kind, n.Kind, strings.Join(kinds, ", "))
		}
		if n.Origin == model.OriginObserved {
			return attr, Quote(n.ID), nil
		}
		return attr, string(n.Key), nil
	}
	return "", "", fmt.Errorf("no box %q; use a reference like vpc.main or a synced ID from list_resources", in)
}

// otherParents lists the parent attributes of kind other than keep, so
// placing a resource in one box clears any other placement.
func otherParents(kind lang.Kind, keep string) []string {
	spec, _ := lang.SpecFor(kind)
	var out []string
	for _, a := range spec.ParentAttrs() {
		if a != keep {
			out = append(out, a)
		}
	}
	return out
}

// Quote renders s as an HCL string literal (escaping ${ and quotes).
func Quote(s string) string {
	return string(hclwrite.TokensForValue(cty.StringVal(s)).Bytes())
}

// RefExpr writes kind.name as a reference and anything else as a string.
func RefExpr(s string) string {
	if RefPattern.MatchString(s) {
		if _, ok := lang.SpecFor(lang.Kind(strings.SplitN(s, ".", 2)[0])); ok {
			return s
		}
	}
	return Quote(s)
}

// LabelPart turns service.api, an ARN or a title into a short label part: api.
func LabelPart(ref string) string {
	tail := ref
	if i := strings.LastIndexAny(tail, "./:"); i >= 0 && i < len(tail)-1 {
		tail = tail[i+1:]
	}
	tail = strings.ReplaceAll(tail, " ", "_")
	var b strings.Builder
	for _, r := range strings.ToLower(tail) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == '-':
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "x"
	}
	return b.String()
}

// Describe says in one line what an edit did: "created note api-note in annotations.iw".
func Describe(res Result, u Upsert) string {
	verb := "updated"
	switch {
	case res.Removed:
		verb = "removed"
	case res.Created:
		verb = "created"
	}
	return strings.TrimSpace(fmt.Sprintf("%s %s %s in %s", verb, u.BlockType, strings.Join(u.Labels, " "), res.File))
}
