// Package view turns a resolved model into scenes the web viewer draws: which
// box each resource sits in, what its panel shows, and what each target changes.
// The browser only lays boxes out and renders them.
package view

import (
	"fmt"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
)

// BoxKind is the kind of a box on the map.
type BoxKind string

const (
	BoxAccount BoxKind = "account"
	BoxVPC     BoxKind = "vpc"
	BoxSubnet  BoxKind = "subnet"
	BoxCluster BoxKind = "cluster"
	BoxGlobal  BoxKind = "global"
	BoxOutside BoxKind = "outside"
	BoxProject BoxKind = "project"
)

// Change marks what a target does to a box, node or edge.
type Change string

const (
	ChangeNone    Change = ""
	ChangeAdded   Change = "added"
	ChangeRemoved Change = "removed"
	ChangeMoved   Change = "moved"
)

// Detail is one row of a panel.
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Rule is one inbound security group rule, with the source resolved to a name.
type Rule struct {
	Protocol    string `json:"protocol"`
	Ports       string `json:"ports"`
	From        string `json:"from,omitempty"`
	FromKey     string `json:"fromKey,omitempty"`
	CIDR        string `json:"cidr,omitempty"`
	Description string `json:"description,omitempty"`
}

// SecurityGroup is a security group attached to a resource.
type SecurityGroup struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Inbound []Rule `json:"inbound"`
}

// Credentials lists names only: roles and secret names.
type Credentials struct {
	TaskRole      string   `json:"taskRole,omitempty"`
	ExecutionRole string   `json:"executionRole,omitempty"`
	Secrets       []string `json:"secrets,omitempty"`
}

// Info is what the panel shows for a box or a node.
type Info struct {
	Key            string          `json:"key"`
	Kind           lang.Kind       `json:"kind"`
	Title          string          `json:"title"`
	ID             string          `json:"id,omitempty"`
	Origin         string          `json:"origin"`
	System         string          `json:"system,omitempty"`
	Subnets        []string        `json:"subnets,omitempty"`
	Details        []Detail        `json:"details"`
	SecurityGroups []SecurityGroup `json:"securityGroups,omitempty"`
	Inbound        []Rule          `json:"inbound,omitempty"`
	Credentials    *Credentials    `json:"credentials,omitempty"`
	Notes          []string        `json:"notes,omitempty"`
	// NoteNames are the note blocks' names, in the same order as Notes.
	NoteNames []string `json:"noteNames,omitempty"`
	// PlacedByHand is true when a hand-written block set the box of a synced
	// resource (edit mode offers to put it back where sync found it).
	PlacedByHand bool   `json:"placedByHand,omitempty"`
	Change       Change `json:"change,omitempty"`
	// Health is the resource's state as one word, from its status attribute.
	Health Health `json:"health,omitempty"`
}

// Health summarizes a provider status for the map.
type Health string

const (
	HealthUnknown Health = ""
	HealthOK      Health = "ok"
	HealthFailed  Health = "failed"
	HealthPending Health = "pending"
)

// Status words providers use, lower case. Anything else is unknown.
var (
	okStatus      = map[string]bool{"success": true, "active": true, "active_healthy": true, "available": true, "running": true, "deployed": true, "healthy": true}
	failedStatus  = map[string]bool{"failed": true, "crashed": true, "error": true, "removed": true, "unhealthy": true, "inactive": true}
	pendingStatus = map[string]bool{"building": true, "deploying": true, "initializing": true, "queued": true, "waiting": true, "coming_up": true, "restoring": true, "paused": true, "sleeping": true, "inprogress": true, "pending": true, "stopping": true, "creating": true, "modifying": true}
)

// HealthOf reads a status attribute such as Railway's latest deployment or
// Supabase's project status.
func HealthOf(status string) Health {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case okStatus[s]:
		return HealthOK
	case failedStatus[s]:
		return HealthFailed
	case pendingStatus[s]:
		return HealthPending
	}
	return HealthUnknown
}

// Box is a container on the map.
type Box struct {
	ID     string  `json:"id"`
	Kind   BoxKind `json:"kind"`
	Title  string  `json:"title"`
	Parent string  `json:"parent,omitempty"`
	// Provider is set on account boxes: aws, cloudflare, supabase, ...
	Provider string `json:"provider,omitempty"`
	// Info is set when the box is a resource (account, VPC, cluster).
	Info   *Info  `json:"info,omitempty"`
	Change Change `json:"change,omitempty"`
}

// Node is a resource drawn as a shape inside a box.
type Node struct {
	Info
	Box    string `json:"box"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Edge is a connection.
type Edge struct {
	Hosts    []string `json:"hosts,omitempty"`
	ID       string   `json:"id"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Kind     string   `json:"kind"`
	Via      string   `json:"via,omitempty"`
	Note     string   `json:"note,omitempty"`
	Evidence string   `json:"evidence,omitempty"`
	Observed bool     `json:"observed"`
	Change   Change   `json:"change,omitempty"`
}

// Scene is one state to draw: the current state, a target or a work space.
type Scene struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Boxes []Box  `json:"boxes"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	// Kind is SceneSpace for a work space (docs/SPACES.md); empty otherwise.
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	// Compared is true when Change marks compare the space with the current map.
	Compared bool `json:"compared,omitempty"`
	// Errors are the space's own validation errors.
	Errors []string `json:"errors,omitempty"`
}

// SceneSpace is the Kind of a work space scene.
const SceneSpace = "space"

// System is a named group, for the legend.
type System struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Color string `json:"color"`
}

// Document is everything the viewer loads.
type Document struct {
	Title   string  `json:"title"`
	Current Scene   `json:"current"`
	Targets []Scene `json:"targets"`
	// Spaces are the work spaces in spaces/ (docs/SPACES.md).
	Spaces []Scene `json:"spaces"`
	// Placement lists, for each box kind, the resource kinds that can be put
	// in it; "" holds the kinds that need no box. The editor offers only these.
	Placement map[string][]string `json:"placement"`
	Systems   []System            `json:"systems"`
	Errors    []string            `json:"errors"`
	Warnings  int                 `json:"warnings"`
	// Gaps are sources that could not read everything at the last sync:
	// the map is missing what they skipped.
	Gaps []Gap `json:"gaps"`
}

// Gap is one source's skipped parts. Account is the account box, if any.
type Gap struct {
	Source  string   `json:"source"`
	Type    string   `json:"type"`
	Account string   `json:"account,omitempty"`
	Skipped []string `json:"skipped"`
}

// containerKinds are resources drawn as boxes rather than shapes.
var containerKinds = map[lang.Kind]BoxKind{
	lang.KindAccount: BoxAccount,
	lang.KindVPC:     BoxVPC,
	lang.KindSubnet:  BoxSubnet,
	lang.KindCluster: BoxCluster,
	lang.KindProject: BoxProject,
}

// Box IDs that are not resources.
const (
	outsideBoxID   = "outside"
	defaultAccount = "account"
	globalSuffix   = "/global"
)

// CurrentSceneName names the current state.
const CurrentSceneName = "current"

// Build makes the document for m.
func Build(title string, m model.Model) Document {
	doc := Document{Title: title, Errors: []string{}, Targets: []Scene{}, Spaces: []Scene{}, Gaps: []Gap{}, Placement: Placement()}
	for _, g := range m.Gaps {
		gap := Gap{Source: g.Source, Type: g.Type, Skipped: g.Skipped}
		if g.HasAccount {
			gap.Account = string(g.Account)
		}
		doc.Gaps = append(doc.Gaps, gap)
	}
	for _, s := range m.Systems {
		doc.Systems = append(doc.Systems, System{Name: s.Name, Title: s.Title, Color: s.Color})
	}
	notes := map[model.NodeKey][]model.Note{}
	for _, n := range m.Notes {
		notes[n.On] = append(notes[n.On], n)
	}
	doc.Current = build(CurrentSceneName, "", m.Nodes, m.Edges, notes, marks{})
	for _, t := range m.Targets {
		doc.Targets = append(doc.Targets, buildTarget(m, t, notes))
	}
	return doc
}

// marks are a target's changes, by node key.
type marks struct {
	removed map[model.NodeKey]bool
	moved   map[model.NodeKey]bool
	added   map[model.NodeKey]bool
	edges   map[string]Change
}

func buildTarget(m model.Model, t model.Target, notes map[model.NodeKey][]model.Note) Scene {
	mk := marks{removed: map[model.NodeKey]bool{}, moved: map[model.NodeKey]bool{}, added: map[model.NodeKey]bool{}, edges: map[string]Change{}}
	nodes := make([]model.Node, 0, len(m.Nodes)+len(t.Added))
	for _, n := range m.Nodes {
		nodes = append(nodes, n)
	}
	for _, r := range t.Removed {
		mk.removed[r] = true
	}
	for _, mv := range t.Moves {
		for i := range nodes {
			if nodes[i].Key == mv.Node {
				nodes[i].Parent, nodes[i].HasParent = mv.NewParent, true
				mk.moved[mv.Node] = true
			}
		}
	}
	for _, a := range t.Added {
		nodes = append(nodes, a)
		mk.added[a.Key] = true
	}
	edges := append([]model.Edge{}, m.Edges...)
	for _, e := range t.Edges {
		edges = append(edges, e)
		mk.edges[edgeID(e)] = ChangeAdded
	}
	title := t.Title
	if title == "" {
		title = t.Name
	}
	return build(t.Name, title, nodes, edges, notes, mk)
}

func edgeID(e model.Edge) string {
	if e.Observed {
		return "observed:" + e.Name
	}
	return "connection." + e.Name
}

type builder struct {
	byKey   map[model.NodeKey]model.Node
	scene   Scene
	boxes   map[string]bool
	notes   map[model.NodeKey][]model.Note
	marks   marks
	account string // the only account box, when there is one
}

func build(name, title string, nodes []model.Node, edges []model.Edge, notes map[model.NodeKey][]model.Note, mk marks) Scene {
	b := &builder{byKey: map[model.NodeKey]model.Node{}, scene: Scene{Name: name, Title: title, Boxes: []Box{}, Nodes: []Node{}, Edges: []Edge{}},
		boxes: map[string]bool{}, notes: notes, marks: mk}
	for _, n := range nodes {
		b.byKey[n.Key] = n
	}
	var accounts []model.NodeKey
	for _, n := range nodes {
		if n.Kind == lang.KindAccount {
			accounts = append(accounts, n.Key)
		}
	}
	if len(accounts) == 1 {
		b.account = string(accounts[0])
	}
	// Containers first, parents before children, so the viewer can nest them.
	for _, kind := range []lang.Kind{lang.KindAccount, lang.KindProject, lang.KindVPC, lang.KindSubnet, lang.KindCluster} {
		for _, n := range nodes {
			if n.Kind == kind {
				b.containerBox(n)
			}
		}
	}
	for _, n := range nodes {
		if _, isBox := containerKinds[n.Kind]; isBox {
			continue
		}
		info := b.info(n)
		b.scene.Nodes = append(b.scene.Nodes, Node{Info: info, Box: b.boxFor(n), Hidden: n.Kind == lang.KindSecurityGroup})
	}
	for _, e := range edges {
		id := edgeID(e)
		change := b.marks.edges[id]
		if b.marks.removed[e.From] || b.marks.removed[e.To] {
			change = ChangeRemoved
		}
		hosts := e.Hosts
		if e.Via == "alb_rule" {
			hosts = forwardHosts(b.byKey[e.From], b.byKey[e.To])
		}
		b.scene.Edges = append(b.scene.Edges, Edge{Hosts: hosts, ID: id, From: string(e.From), To: string(e.To), Kind: e.Kind, Via: e.Via,
			Note: e.Note, Evidence: e.Evidence, Observed: e.Observed, Change: change})
	}
	return b.scene
}

// Match listener rules to the concrete service. The same load balancer can
// forward unrelated applications, so its identity alone is insufficient.
func forwardHosts(lb, service model.Node) []string {
	var hosts []string
	for _, listener := range lb.Nested {
		if listener.Type != "listener" {
			continue
		}
		for _, rule := range listener.Body.Nested {
			for _, ref := range rule.Body.Attrs["forward"].Refs {
				if (ref.ByID && ref.ID == service.ID) || (!ref.ByID && ref.String() == string(service.Key)) {
					for _, host := range strings.Split(rule.Body.Attrs["host"].Str, ",") {
						host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
						if host != "" {
							hosts = append(hosts, host)
						}
					}
				}
			}
		}
	}
	return hosts
}

func (b *builder) change(key model.NodeKey) Change {
	switch {
	case b.marks.removed[key]:
		return ChangeRemoved
	case b.marks.added[key]:
		return ChangeAdded
	case b.marks.moved[key]:
		return ChangeMoved
	}
	return ChangeNone
}

func (b *builder) addBox(box Box) {
	if b.boxes[box.ID] {
		return
	}
	if box.Parent != "" && !b.boxes[box.Parent] {
		box.Parent = ""
	}
	b.boxes[box.ID] = true
	b.scene.Boxes = append(b.scene.Boxes, box)
}

func (b *builder) containerBox(n model.Node) {
	info := b.info(n)
	box := Box{ID: string(n.Key), Kind: containerKinds[n.Kind], Title: info.Title, Info: &info, Change: info.Change}
	switch n.Kind {
	case lang.KindAccount:
		box.Provider = n.Attrs[lang.AttrProv].Str
		if box.Provider == "" {
			box.Provider = lang.ProviderAWS
		}
	case lang.KindVPC, lang.KindProject:
		box.Parent = b.accountOf(n)
	case lang.KindSubnet:
		box.Parent = string(n.Parent)
	case lang.KindCluster:
		box.Parent = string(n.Parent)
		if subnet := b.clusterSubnet(n); subnet != "" {
			box.Parent = subnet
		}
	}
	b.addBox(box)
}

// accountOf is the account box a node sits in.
func (b *builder) accountOf(n model.Node) string {
	if n.HasParent && b.byKey[n.Parent].Kind == lang.KindAccount {
		return string(n.Parent)
	}
	if b.account != "" {
		return b.account
	}
	b.addBox(Box{ID: defaultAccount, Kind: BoxAccount, Title: "AWS"})
	return defaultAccount
}

// vpcOf follows parents up to a VPC.
func (b *builder) vpcOf(n model.Node) (model.Node, bool) {
	for i := 0; i < 8 && n.HasParent; i++ {
		p, ok := b.byKey[n.Parent]
		if !ok {
			return model.Node{}, false
		}
		if p.Kind == lang.KindVPC {
			return p, true
		}
		n = p
	}
	return model.Node{}, false
}

// A configured subnet list can describe several eligible locations. Only
// nest a resource when the placement is unambiguous and within its VPC.
func (b *builder) singleSubnet(n model.Node) string {
	refs := n.Refs[lang.AttrSubnets]
	if len(refs) != 1 {
		return ""
	}
	subnet, ok := b.byKey[refs[0]]
	vpc, hasVPC := b.vpcOf(n)
	if !ok || subnet.Kind != lang.KindSubnet || !hasVPC || subnet.Parent != vpc.Key {
		return ""
	}
	return string(subnet.Key)
}

// Keep the service hierarchy intact. A shared cluster belongs at the VPC
// level unless all its services agree on one subnet.
func (b *builder) clusterSubnet(cluster model.Node) string {
	var common string
	for _, n := range b.byKey {
		if n.Kind != lang.KindService || n.Parent != cluster.Key || b.marks.removed[n.Key] {
			continue
		}
		subnet := b.singleSubnet(n)
		if subnet == "" || (common != "" && common != subnet) {
			return ""
		}
		common = subnet
	}
	return common
}

func (b *builder) boxFor(n model.Node) string {
	switch n.Kind {
	case lang.KindService, lang.KindNAT:
		if n.HasParent && b.boxes[string(n.Parent)] {
			return string(n.Parent)
		}
		return b.accountOf(n)
	case lang.KindWebsite, lang.KindLoadBalancer, lang.KindDatabase, lang.KindCache, lang.KindFunction, lang.KindKV, lang.KindQueue, lang.KindBucket, lang.KindResource, lang.KindInstance:
		if id, ok := b.parentBox(n); ok {
			return id
		}
		if vpc, ok := b.vpcOf(n); ok {
			if subnet := b.singleSubnet(n); subnet != "" {
				return subnet
			}
			return string(vpc.Key)
		}
	case lang.KindSecurityGroup:
		if vpc, ok := b.vpcOf(n); ok {
			return string(vpc.Key)
		}
		return b.accountOf(n)
	case lang.KindExternal:
		b.addBox(Box{ID: outsideBoxID, Kind: BoxOutside, Title: "External"})
		return outsideBoxID
	}
	// bucket, dns_record, role and anything else account-wide
	acct := b.accountOf(n)
	id := acct + globalSuffix
	b.addBox(Box{ID: id, Kind: BoxGlobal, Title: "Account-wide", Parent: acct})
	return id
}

// parentBox returns the box of n's parent when that parent is itself drawn as
// a box other than a VPC (a project or a cluster): resources that sit right in
// a project or cluster go there; those in a VPC go to a subnet tier instead.
func (b *builder) parentBox(n model.Node) (string, bool) {
	if !n.HasParent {
		return "", false
	}
	p, ok := b.byKey[n.Parent]
	if !ok || !b.boxes[string(p.Key)] {
		return "", false
	}
	switch p.Kind {
	case lang.KindProject, lang.KindCluster, lang.KindSubnet:
		return string(p.Key), true
	}
	return "", false
}

// info fills the panel data of n.
func (b *builder) info(n model.Node) Info {
	info := Info{Key: string(n.Key), Kind: n.Kind, Title: Title(n), ID: n.ID, Origin: originName(n.Origin),
		Health: HealthOf(n.Attrs["status"].Str),
		System: n.System, Change: b.change(n.Key), Details: []Detail{}, PlacedByHand: n.PlacedByHand()}
	if n.Kind == lang.KindFunction && n.Attrs["platform"].Str == "cloudflare-pages" {
		info.Kind = lang.KindWebsite
	}
	for _, subnet := range n.Refs[lang.AttrSubnets] {
		if b.byKey[subnet].Kind == lang.KindSubnet {
			info.Subnets = append(info.Subnets, string(subnet))
		}
	}
	for _, note := range b.notes[n.Key] {
		info.Notes = append(info.Notes, note.Text)
		info.NoteNames = append(info.NoteNames, note.Name)
	}
	spec, _ := lang.SpecFor(n.Kind)
	for _, a := range spec.Attrs {
		v, ok := n.Attrs[a.Name]
		if !ok || hiddenDetail[a.Name] {
			continue
		}
		info.Details = append(info.Details, Detail{Label: a.Name, Value: b.render(n, a, v)})
	}
	for _, key := range n.Refs[lang.AttrSGs] {
		if sg, ok := b.byKey[key]; ok {
			info.SecurityGroups = append(info.SecurityGroups, SecurityGroup{Key: string(key), Title: Title(sg), Inbound: b.rules(sg)})
		}
	}
	if n.Kind == lang.KindSecurityGroup {
		info.Inbound = b.rules(n)
	}
	if n.Kind == lang.KindService || n.Kind == lang.KindFunction {
		c := &Credentials{TaskRole: n.Attrs["task_role"].Str, ExecutionRole: n.Attrs["execution_role"].Str, Secrets: n.Attrs["secrets"].List}
		if c.TaskRole != "" || c.ExecutionRole != "" || len(c.Secrets) > 0 {
			info.Credentials = c
		}
	}
	return info
}

// hiddenDetail are attributes shown elsewhere (header, panels) or noise.
var hiddenDetail = map[string]bool{
	"endpoint_hashes": true,
	lang.AttrTitle:    true, lang.AttrID: true, lang.AttrSystem: true, lang.AttrSGs: true,
	"task_role": true, "execution_role": true, "secrets": true,
}

func (b *builder) render(n model.Node, a lang.AttrSpec, v lang.Value) string {
	switch a.Type {
	case lang.TypeRef, lang.TypeRefList:
		var names []string
		for _, k := range n.Refs[a.Name] {
			if t, ok := b.byKey[k]; ok {
				names = append(names, Title(t))
			}
		}
		if len(names) == 0 {
			for _, r := range v.Refs {
				names = append(names, strings.Trim(r.String(), `"`))
			}
		}
		return strings.Join(names, ", ")
	case lang.TypeBool:
		return fmt.Sprint(v.Bool)
	case lang.TypeNumber:
		return fmt.Sprint(v.Num)
	case lang.TypeStringList:
		return strings.Join(v.List, ", ")
	case lang.TypeStringMap:
		keys := make([]string, 0, len(v.Map))
		for k := range v.Map {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + v.Map[k]
		}
		return strings.Join(parts, ", ")
	}
	return v.Str
}

func (b *builder) rules(sg model.Node) []Rule {
	var out []Rule
	for _, nb := range sg.Nested {
		if nb.Type != "inbound" {
			continue
		}
		r := Rule{Protocol: nb.Body.Attrs["protocol"].Str, Ports: nb.Body.Attrs["ports"].Str, CIDR: nb.Body.Attrs["cidr"].Str,
			Description: nb.Body.Attrs["description"].Str}
		if from, ok := nb.Body.Attrs[lang.AttrFrom]; ok && len(from.Refs) == 1 {
			ref := from.Refs[0]
			r.From = strings.Trim(ref.String(), `"`)
			for _, n := range b.byKey {
				if (ref.ByID && n.ID == ref.ID) || (!ref.ByID && n.Kind == ref.Kind && n.Name == ref.Name) {
					r.From, r.FromKey = Title(n), string(n.Key)
					break
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// Title is the name a reader knows a node by: a hand-written title, then the
// hand-written name, then the synced title, then a short ID.
func Title(n model.Node) string {
	if t, ok := n.Attrs[lang.AttrTitle]; ok && t.Str != "" {
		return t.Str
	}
	if n.Origin != model.OriginObserved {
		return n.Name
	}
	id := n.ID
	if i := strings.LastIndexAny(id, "/:"); i >= 0 && i < len(id)-1 {
		return id[i+1:]
	}
	return id
}

func originName(o model.Origin) string {
	switch o {
	case model.OriginObserved:
		return "observed"
	case model.OriginMerged:
		return "named"
	}
	return "written"
}

// Placement maps each box kind to the resource kinds that can sit in it, from
// the schema; "" lists the kinds that may stand without a box.
func Placement() map[string][]string {
	out := map[string][]string{}
	for _, s := range lang.Specs {
		if s.Category != lang.CategoryResource {
			continue
		}
		for _, k := range s.ParentKinds() {
			out[string(k)] = append(out[string(k)], string(s.Kind))
		}
		if !s.ParentRequired {
			out[""] = append(out[""], string(s.Kind))
		}
	}
	return out
}
