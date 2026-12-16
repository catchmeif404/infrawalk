package lang

import "github.com/hashicorp/hcl/v2"

// Ref is one unresolved reference. Exactly one form is set, as told by ByAwsID:
// a traversal kind.name (hand-written files), or an AWS ID string.
type Ref struct {
	ByAwsID bool
	Kind    Kind
	Name    string
	AwsID   string
	Range   hcl.Range
}

// String renders the reference the way a user wrote it.
func (r Ref) String() string {
	if r.ByAwsID {
		return `"` + r.AwsID + `"`
	}
	return string(r.Kind) + "." + r.Name
}

// Value is a decoded attribute value. Only the field that matches Type is set.
type Value struct {
	Type  AttrType
	Str   string
	Bool  bool
	Num   float64
	List  []string
	Map   map[string]string
	Refs  []Ref
	Range hcl.Range
}

// Body holds the decoded attributes and nested blocks of one block.
type Body struct {
	Attrs  map[string]Value
	Nested []Nested
	// Failed names attributes that were written but could not be decoded
	// (already reported), so later checks do not report them as missing.
	Failed map[string]bool
}

// Has reports whether the attribute was set.
func (b Body) Has(name string) bool {
	_, ok := b.Attrs[name]
	return ok
}

// Nested is a decoded nested block such as inbound {} or listener {}.
type Nested struct {
	Type  string
	Body  Body
	Range hcl.Range
}

// Item is a top-level kind "name" {} block (resource, connection, system, note).
type Item struct {
	Kind Kind
	Name string
	Body Body
	// Observed is true for blocks read from the observed directory,
	// whose labels are AWS IDs.
	Observed   bool
	DeclRange  hcl.Range
	LabelRange hcl.Range
}

// AwsID returns the AWS ID of the item: its label for observed items,
// the aws_id attribute for hand-written ones. ok is false when none.
func (it Item) AwsID() (id string, ok bool) {
	if it.Observed {
		return it.Name, true
	}
	v, ok := it.Body.Attrs[AttrAwsID]
	return v.Str, ok
}

// Move is one move {} block inside a target.
type Move struct {
	Resource Ref
	To       Ref
	Range    hcl.Range
}

// Target is a target "name" {} overlay.
type Target struct {
	Name      string
	Title     string
	Remove    []Ref
	Moves     []Move
	Items     []Item
	DeclRange hcl.Range
}

// Source is a source "aws" "name" {} block.
type Source struct {
	Type      string
	Name      string
	Body      Body
	DeclRange hcl.Range
}

// Config is everything decoded from one directory.
type Config struct {
	Dir         string
	ObservedDir string
	Items       []Item
	Targets     []Target
	Sources     []Source
	// Files maps file name to its parsed file, for printing source snippets.
	Files map[string]*hcl.File
}
