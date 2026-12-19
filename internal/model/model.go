// Package model merges observed and hand-written items into one resolved
// model: every reference points at a node, every node knows its parent box.
package model

import (
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/hashicorp/hcl/v2"
)

// NodeKey identifies a node: kind.name for named nodes, kind["aws-id"] for
// observed nodes that no hand-written block names.
type NodeKey string

// Origin says where a node's values came from.
type Origin int

const (
	// OriginObserved: only in observed files (synced, not named by a person).
	OriginObserved Origin = iota
	// OriginDeclared: only in hand-written files (not synced, or not in AWS).
	OriginDeclared
	// OriginMerged: a hand-written block with id matched an observed one.
	OriginMerged
)

// Node is one resource on the map.
type Node struct {
	Key    NodeKey
	Kind   lang.Kind
	Name   string
	ID     string
	Origin Origin
	// Attrs holds observed values overlaid by hand-written ones.
	Attrs  map[string]lang.Value
	Nested []lang.Nested
	// Parent is the box this node sits in; HasParent is false at top level.
	Parent    NodeKey
	HasParent bool
	// Refs holds resolved references by attribute name.
	Refs      map[string][]NodeKey
	System    string
	HasSystem bool
	DeclRange hcl.Range
	// failed names attributes that were written but did not decode.
	failed map[string]bool
	// declared names attributes a hand-written block set on a synced
	// resource; a parent set there wins over the synced one.
	declared map[string]bool
	// skipParentCheck is set when the node is already reported as broken.
	skipParentCheck bool
}

// Edge is one connection.
type Edge struct {
	Hosts    []string // matched inventory hostnames for a configured endpoint
	Name     string
	From, To NodeKey
	Kind     string
	Via      string
	Note     string
	Evidence string
	Observed bool
}

// System is a named group of resources.
type System struct {
	Name, Title, Color string
}

// Note is a person's note on a resource.
type Note struct {
	Name string
	On   NodeKey
	Text string
}

// Move puts a node in another box in a target.
type Move struct {
	Node      NodeKey
	NewParent NodeKey
}

// Target is a planned state on top of the current one.
type Target struct {
	Name    string
	Title   string
	Removed []NodeKey
	Moves   []Move
	Added   []Node
	Edges   []Edge
}

// Model is the resolved current state plus targets.
type Model struct {
	Nodes   []Node
	Edges   []Edge
	Systems []System
	Notes   []Note
	Targets []Target
	// Gaps are sources that could not read everything at the last sync.
	Gaps []Gap
}

// Gap is what one source skipped at the last sync, and the account it read.
type Gap struct {
	Source, Type string
	// Account is the account node, when it is on the map.
	Account    NodeKey
	HasAccount bool
	Skipped    []string
}

// Counts summarizes a model for CLI output.
type Counts struct {
	Nodes, Observed, Declared, Merged, Edges, Systems, Notes, Targets int
}

// Count returns the counts of m.
func (m Model) Count() Counts {
	c := Counts{Nodes: len(m.Nodes), Edges: len(m.Edges), Systems: len(m.Systems), Notes: len(m.Notes), Targets: len(m.Targets)}
	for _, n := range m.Nodes {
		switch n.Origin {
		case OriginObserved:
			c.Observed++
		case OriginDeclared:
			c.Declared++
		case OriginMerged:
			c.Merged++
		}
	}
	return c
}

// PlacedByHand reports whether a hand-written block set the box of this synced
// resource, overriding where sync found it.
func (n Node) PlacedByHand() bool {
	if n.Origin != OriginMerged {
		return false
	}
	spec, _ := lang.SpecFor(n.Kind)
	for _, a := range spec.ParentAttrs() {
		if n.declared[a] {
			return true
		}
	}
	return false
}
