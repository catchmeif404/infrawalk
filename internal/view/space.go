package view

import (
	"maps"

	"github.com/catchmeif404/infrawalk/internal/model"
)

// SpaceMeta describes a work space to build.
type SpaceMeta struct {
	Name, Title, Description string
	// Compare marks what differs from the current map.
	Compare bool
	Errors  []string
}

// identity is what a resource is across the current map and a space: its
// synced ID, else its key (a resource only written by hand).
func identity(n model.Node) string {
	if n.ID != "" {
		return "id:" + n.ID
	}
	return "key:" + string(n.Key)
}

// BuildSpace builds the scene of a work space. Compared with the current
// map, resources the space adds are marked added, ones it moves moved, and
// ones it lacks are drawn as removed ghosts where they were.
func BuildSpace(meta SpaceMeta, cur, sp model.Model) Scene {
	notes := map[model.NodeKey][]model.Note{}
	for _, n := range sp.Notes {
		notes[n.On] = append(notes[n.On], n)
	}
	mk := marks{removed: map[model.NodeKey]bool{}, moved: map[model.NodeKey]bool{}, added: map[model.NodeKey]bool{}, edges: map[string]Change{}}
	nodes := append([]model.Node{}, sp.Nodes...)
	if meta.Compare {
		nodes = compare(cur, sp, nodes, &mk)
	}
	scene := build(meta.Name, meta.Title, nodes, sp.Edges, notes, mk)
	scene.Kind = SceneSpace
	scene.Description = meta.Description
	scene.Compared = meta.Compare
	scene.Errors = meta.Errors
	return scene
}

func compare(cur, sp model.Model, nodes []model.Node, mk *marks) []model.Node {
	curBy := map[string]model.Node{}
	curKey := map[model.NodeKey]string{}
	for _, n := range cur.Nodes {
		id := identity(n)
		curBy[id] = n
		curKey[n.Key] = id
	}
	spBy := map[string]model.NodeKey{}
	spKey := map[model.NodeKey]string{}
	for _, n := range sp.Nodes {
		id := identity(n)
		spBy[id] = n.Key
		spKey[n.Key] = id
	}
	parentOf := func(has bool, p model.NodeKey, keys map[model.NodeKey]string) string {
		if !has {
			return ""
		}
		return keys[p]
	}
	for _, n := range sp.Nodes {
		c, ok := curBy[spKey[n.Key]]
		switch {
		case !ok:
			mk.added[n.Key] = true
		case parentOf(n.HasParent, n.Parent, spKey) != parentOf(c.HasParent, c.Parent, curKey):
			mk.moved[n.Key] = true
		}
	}
	// What the space lacks is drawn where it was, as a removed ghost.
	ghostBy := map[string]model.NodeKey{}
	var ghosts []model.Node
	for _, n := range cur.Nodes {
		id := identity(n)
		if _, ok := spBy[id]; ok {
			continue
		}
		g := n
		g.Key = model.NodeKey("removed:" + string(n.Key))
		ghostBy[id] = g.Key
		ghosts = append(ghosts, g)
	}
	for i := range ghosts {
		g := &ghosts[i]
		g.Refs = maps.Clone(g.Refs)
		for attr, refs := range g.Refs {
			mapped := make([]model.NodeKey, 0, len(refs))
			for _, ref := range refs {
				id := curKey[ref]
				if key, ok := spBy[id]; ok {
					mapped = append(mapped, key)
				} else if key, ok := ghostBy[id]; ok {
					mapped = append(mapped, key)
				}
			}
			g.Refs[attr] = mapped
		}
		if !g.HasParent {
			continue
		}
		pid := curKey[g.Parent]
		if k, ok := spBy[pid]; ok {
			g.Parent = k
		} else if k, ok := ghostBy[pid]; ok {
			g.Parent = k
		} else {
			g.HasParent = false
		}
		mk.removed[g.Key] = true
	}
	for i := range ghosts {
		mk.removed[ghosts[i].Key] = true // top-level ghosts too
	}
	// Connections the current map lacks are added.
	have := map[[3]string]bool{}
	for _, e := range cur.Edges {
		have[[3]string{curKey[e.From], curKey[e.To], e.Kind}] = true
	}
	for _, e := range sp.Edges {
		if !have[[3]string{spKey[e.From], spKey[e.To], e.Kind}] {
			mk.edges[edgeID(e)] = ChangeAdded
		}
	}
	return append(nodes, ghosts...)
}
