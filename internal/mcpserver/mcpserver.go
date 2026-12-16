// Package mcpserver lets an AI read the map, edit hand-written files and run
// sync over MCP (stdio). Reads come from the same model the viewer uses;
// edits go through package edit, so they keep comments, refuse secrets and
// roll back when they would break validation. Observed files are only ever
// written by sync.
package mcpserver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/catchmeif404/infrawalk/internal/plan"
	"github.com/catchmeif404/infrawalk/internal/syncer"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zclconf/go-cty/cty"
)

// ServerName is how the server introduces itself.
const ServerName = "infrawalk"

const defaultListLimit = 200

// refPattern is a kind.name reference.
var refPattern = regexp.MustCompile(`^[a-z_]+\.[a-z0-9][a-z0-9_-]*$`)

// New builds the server for dir. log receives sync progress.
func New(dir, version string, log io.Writer) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: ServerName, Version: version}, &mcp.ServerOptions{
		Instructions: "infrawalk maps infrastructure written in HCL (*.iw.hcl). observed/*.iw.hcl is written only by sync " +
			"(read-only reads of AWS and plugin providers); hand-written files name synced resources through id and add systems, notes, connections " +
			"and targets. Start with overview, find resources with list_resources, read one with get_resource. " +
			"Sync reads some services in depth (VPCs, subnets, ECS, load balancers, RDS, ElastiCache, S3, Route 53) and only lists the rest " +
			"(kind resource, plus Lambda functions, SQS queues and DynamoDB tables) at account level: it does not know where they sit or what they talk to. " +
			"Complete the map from what you can read (application config, IaC, docs): annotate with `in` moves a resource into its VPC, subnet, " +
			"cluster or project, and upsert_block with block_type connection adds a connection. Edits keep " +
			"comments, refuse secret values and are undone if they break validation. Never write secret values: names only.",
	})
	h := &handlers{dir: dir, log: log}
	ro := &mcp.ToolAnnotations{ReadOnlyHint: true}
	writes := &mcp.ToolAnnotations{DestructiveHint: ptr(false)}

	mcp.AddTool(s, &mcp.Tool{Name: "overview", Annotations: ro,
		Description: "Accounts, VPCs, counts, unnamed resources, targets and validation errors of the map."}, h.overview)
	mcp.AddTool(s, &mcp.Tool{Name: "list_resources", Annotations: ro,
		Description: "List resources, filtered by kind, text (name, ID, details) or only those without a hand-written name."}, h.list)
	mcp.AddTool(s, &mcp.Tool{Name: "get_resource", Annotations: ro,
		Description: "One resource by key (service.api, cluster[\"arn:...\"]) or ID: details, security groups, role and secret names, notes, connections in and out."}, h.get)
	mcp.AddTool(s, &mcp.Tool{Name: "validate", Annotations: ro,
		Description: "Check every file: syntax, schema, references, parents, targets, secret values."}, h.validate)
	mcp.AddTool(s, &mcp.Tool{Name: "plan", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(true)},
		Description: "Hand-written files vs the last sync (ids that are gone, broken notes). With refresh=true also reads AWS now (read-only) and lists what changed since the last sync."}, h.plan)
	mcp.AddTool(s, &mcp.Tool{Name: "sync", Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(true)},
		Description: "Read AWS (Describe/List/Get only) and replace the generated observed files. Hand-written files are not touched."}, h.sync)
	mcp.AddTool(s, &mcp.Tool{Name: "annotate", Annotations: writes,
		Description: "Give a synced resource a name, title, system and box (`in`: the VPC, subnet, cluster or project it sits in): creates or updates a hand-written block with its id. The box set here wins over the one sync found."}, h.annotate)
	mcp.AddTool(s, &mcp.Tool{Name: "add_note", Annotations: writes,
		Description: "Add or replace a note on a resource."}, h.addNote)
	mcp.AddTool(s, &mcp.Tool{Name: "upsert_block", Annotations: writes,
		Description: "Create or update any hand-written block (system, connection, external, a resource, target, or a block inside a target). Attribute values are HCL expressions as text: \"\\\"Store API\\\"\", \"system.store\", \"true\", \"[\\\"a\\\"]\"."}, h.upsert)
	mcp.AddTool(s, &mcp.Tool{Name: "remove_block", Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true)},
		Description: "Remove a hand-written block (never an observed one)."}, h.remove)
	mcp.AddTool(s, &mcp.Tool{Name: "add_move", Annotations: writes,
		Description: "In a target, move a resource to another box (e.g. a service to another cluster)."}, h.addMove)
	return s
}

// Run serves dir over stdio until the client disconnects.
func Run(ctx context.Context, dir, version string, log io.Writer) error {
	return New(dir, version, log).Run(ctx, &mcp.StdioTransport{})
}

func ptr[T any](v T) *T { return &v }

type handlers struct {
	dir string
	log io.Writer
}

// ── read tools ──────────────────────────────────────────────────────────────

type empty struct{}

type Overview struct {
	Title     string         `json:"title"`
	Counts    map[string]int `json:"counts" jsonschema:"resources by kind"`
	Accounts  []string       `json:"accounts"`
	VPCs      []string       `json:"vpcs"`
	Unnamed   int            `json:"unnamed" jsonschema:"synced resources with no hand-written name"`
	Systems   []string       `json:"systems"`
	Targets   []string       `json:"targets"`
	Errors    []string       `json:"errors"`
	Warnings  int            `json:"warnings"`
	Connected int            `json:"connections"`
}

func (h *handlers) document() view.Document {
	res := validate.Run(h.dir)
	doc := view.Build(filepath.Base(h.dir), res.Model)
	for _, d := range res.Diags {
		if d.Severity == hcl.DiagError {
			doc.Errors = append(doc.Errors, diagLine(h.dir, d))
		} else {
			doc.Warnings++
		}
	}
	return doc
}

func (h *handlers) overview(_ context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, Overview, error) {
	doc := h.document()
	o := Overview{Title: doc.Title, Counts: map[string]int{}, Errors: doc.Errors, Warnings: doc.Warnings,
		Accounts: []string{}, VPCs: []string{}, Systems: []string{}, Targets: []string{}, Connected: len(doc.Current.Edges)}
	for _, b := range doc.Current.Boxes {
		if b.Info == nil {
			continue
		}
		o.Counts[string(b.Info.Kind)]++
		switch b.Kind {
		case view.BoxAccount:
			o.Accounts = append(o.Accounts, fmt.Sprintf("%s (%s)", b.Title, b.ID))
		case view.BoxVPC:
			o.VPCs = append(o.VPCs, fmt.Sprintf("%s (%s)", b.Title, b.ID))
		}
		if b.Info.Origin == "observed" {
			o.Unnamed++
		}
	}
	for _, n := range doc.Current.Nodes {
		o.Counts[string(n.Kind)]++
		if n.Origin == "observed" {
			o.Unnamed++
		}
	}
	for _, s := range doc.Systems {
		o.Systems = append(o.Systems, s.Name)
	}
	for _, t := range doc.Targets {
		o.Targets = append(o.Targets, fmt.Sprintf("%s: %s", t.Name, t.Title))
	}
	return nil, o, nil
}

type ListInput struct {
	Kind        string `json:"kind,omitempty" jsonschema:"only this kind, e.g. service, database, security_group"`
	Query       string `json:"query,omitempty" jsonschema:"text to find in name, key, ID or details"`
	UnnamedOnly bool   `json:"unnamed_only,omitempty" jsonschema:"only synced resources that have no hand-written name"`
	Limit       int    `json:"limit,omitempty" jsonschema:"maximum results, default 200"`
}

type Item struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	ID     string `json:"id,omitempty"`
	Origin string `json:"origin" jsonschema:"observed (synced, unnamed), named (synced + hand-written name) or written (hand-written only)"`
	Box    string `json:"box,omitempty"`
}

type ListOutput struct {
	Items     []Item `json:"items"`
	Truncated bool   `json:"truncated"`
}

func infos(doc view.Document) []Item {
	var out []Item
	for _, b := range doc.Current.Boxes {
		if b.Info != nil {
			out = append(out, Item{Key: b.Info.Key, Kind: string(b.Info.Kind), Title: b.Info.Title, ID: b.Info.ID, Origin: b.Info.Origin, Box: b.Parent})
		}
	}
	for _, n := range doc.Current.Nodes {
		out = append(out, Item{Key: n.Key, Kind: string(n.Kind), Title: n.Title, ID: n.ID, Origin: n.Origin, Box: n.Box})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (h *handlers) list(_ context.Context, _ *mcp.CallToolRequest, in ListInput) (*mcp.CallToolResult, ListOutput, error) {
	doc := h.document()
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	details := map[string]string{}
	for _, n := range doc.Current.Nodes {
		var parts []string
		for _, d := range n.Details {
			parts = append(parts, d.Value)
		}
		details[n.Key] = strings.Join(parts, " ")
	}
	out := ListOutput{Items: []Item{}}
	q := strings.ToLower(in.Query)
	for _, it := range infos(doc) {
		if in.Kind != "" && it.Kind != in.Kind {
			continue
		}
		if in.UnnamedOnly && it.Origin != "observed" {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Key+" "+it.Title+" "+it.ID+" "+details[it.Key]), q) {
			continue
		}
		if len(out.Items) == limit {
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, it)
	}
	return nil, out, nil
}

type GetInput struct {
	Ref string `json:"ref" jsonschema:"key like service.api or cluster[\"arn:...\"], or an ID"`
}

type Link struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Via      string `json:"via,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Note     string `json:"note,omitempty"`
}

type Resource struct {
	view.Info
	Box      string `json:"box,omitempty"`
	Outgoing []Link `json:"outgoing"`
	Incoming []Link `json:"incoming"`
}

func (h *handlers) get(_ context.Context, _ *mcp.CallToolRequest, in GetInput) (*mcp.CallToolResult, Resource, error) {
	doc := h.document()
	titles := map[string]string{}
	var found *Resource
	for _, b := range doc.Current.Boxes {
		if b.Info == nil {
			continue
		}
		titles[b.Info.Key] = b.Info.Title
		if b.Info.Key == in.Ref || (b.Info.ID != "" && b.Info.ID == in.Ref) {
			found = &Resource{Info: *b.Info, Box: b.Parent}
		}
	}
	for _, n := range doc.Current.Nodes {
		titles[n.Key] = n.Title
		if n.Key == in.Ref || (n.ID != "" && n.ID == in.Ref) {
			found = &Resource{Info: n.Info, Box: n.Box}
		}
	}
	if found == nil {
		return nil, Resource{}, fmt.Errorf("no resource %q; use list_resources to find keys", in.Ref)
	}
	found.Outgoing, found.Incoming = []Link{}, []Link{}
	for _, e := range doc.Current.Edges {
		switch found.Key {
		case e.From:
			found.Outgoing = append(found.Outgoing, Link{Key: e.To, Title: titles[e.To], Kind: e.Kind, Via: e.Via, Evidence: e.Evidence, Note: e.Note})
		case e.To:
			found.Incoming = append(found.Incoming, Link{Key: e.From, Title: titles[e.From], Kind: e.Kind, Via: e.Via, Evidence: e.Evidence, Note: e.Note})
		}
	}
	return nil, *found, nil
}

type ValidateOutput struct {
	Valid    bool     `json:"valid"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

func (h *handlers) validate(_ context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, ValidateOutput, error) {
	return nil, h.check(), nil
}

func (h *handlers) check() ValidateOutput {
	res := validate.Run(h.dir)
	out := ValidateOutput{Valid: !res.Diags.HasErrors(), Errors: []string{}, Warnings: []string{}}
	for _, d := range res.Diags {
		if d.Severity == hcl.DiagError {
			out.Errors = append(out.Errors, diagLine(h.dir, d))
		} else {
			out.Warnings = append(out.Warnings, diagLine(h.dir, d))
		}
	}
	return out
}

type PlanInput struct {
	Refresh bool   `json:"refresh,omitempty" jsonschema:"also read AWS now (read-only) and compare with the last sync"`
	Source  string `json:"source,omitempty" jsonschema:"only this source block when refreshing"`
}

func (h *handlers) plan(ctx context.Context, _ *mcp.CallToolRequest, in PlanInput) (*mcp.CallToolResult, plan.Plan, error) {
	res := validate.Run(h.dir)
	if res.Diags.HasErrors() {
		return nil, plan.Plan{}, fmt.Errorf("fix validation errors first:\n%s", strings.Join(h.check().Errors, "\n"))
	}
	p := plan.Written(res.Config, res.Model)
	if in.Refresh {
		_, files, err := syncer.Collect(ctx, h.dir, syncer.Options{Source: in.Source}, h.log)
		if err != nil {
			return nil, plan.Plan{}, err
		}
		fresh, err := plan.LoadFresh(files)
		if err != nil {
			return nil, plan.Plan{}, err
		}
		p.Refreshed = true
		p.Drift = plan.Drift(res.Config, fresh, res.Model)
	}
	if p.Drift == nil {
		p.Drift = []plan.Change{}
	}
	if p.Written == nil {
		p.Written = []plan.Change{}
	}
	if p.Unnamed == nil {
		p.Unnamed = []string{}
	}
	return nil, p, nil
}

type SyncInput struct {
	Source  string   `json:"source,omitempty" jsonschema:"only this source block"`
	Profile string   `json:"profile,omitempty" jsonschema:"AWS profile to use instead of the source's"`
	Regions []string `json:"regions,omitempty" jsonschema:"regions to read instead of the source's"`
}

type SyncOutput struct {
	Log string `json:"log" jsonschema:"progress and read warnings (e.g. AccessDenied parts)"`
	ValidateOutput
}

func (h *handlers) sync(ctx context.Context, _ *mcp.CallToolRequest, in SyncInput) (*mcp.CallToolResult, SyncOutput, error) {
	var log bytes.Buffer
	if _, err := syncer.Sync(ctx, h.dir, syncer.Options{Source: in.Source, Profile: in.Profile, Regions: in.Regions}, &log); err != nil {
		return nil, SyncOutput{}, fmt.Errorf("%w\n%s", err, log.String())
	}
	return nil, SyncOutput{Log: log.String(), ValidateOutput: h.check()}, nil
}

// ── edit tools ──────────────────────────────────────────────────────────────

type EditOutput struct {
	edit.Result
	Message string `json:"message"`
}

type AnnotateInput struct {
	ID     string `json:"id" jsonschema:"ID of a synced resource (as in observed files)"`
	Name   string `json:"name" jsonschema:"short hand-written name: lowercase letters, digits, - and _"`
	Title  string `json:"title,omitempty" jsonschema:"display name"`
	System string `json:"system,omitempty" jsonschema:"name of an existing system block"`
	In     string `json:"in,omitempty" jsonschema:"box to place it in: a reference like vpc.main or the ID of a synced VPC, subnet, cluster, project or account"`
	File   string `json:"file,omitempty" jsonschema:"file for a new block, default annotations.iw.hcl"`
}

func (h *handlers) annotate(_ context.Context, _ *mcp.CallToolRequest, in AnnotateInput) (*mcp.CallToolResult, EditOutput, error) {
	res := validate.Run(h.dir)
	var kind lang.Kind
	for _, n := range res.Model.Nodes {
		if n.ID == in.ID {
			kind = n.Kind
		}
	}
	if kind == "" {
		return nil, EditOutput{}, fmt.Errorf("no synced resource has id %q; run sync or check list_resources", in.ID)
	}
	set := map[string]string{lang.AttrID: quote(in.ID)}
	if in.Title != "" {
		set[lang.AttrTitle] = quote(in.Title)
	}
	if in.System != "" {
		set[lang.AttrSystem] = "system." + in.System
	}
	var unset []string
	if in.In != "" {
		attr, expr, err := placement(res.Model.Nodes, kind, in.In)
		if err != nil {
			return nil, EditOutput{}, err
		}
		set[attr] = expr
		spec, _ := lang.SpecFor(kind)
		for _, a := range spec.ParentAttrs() {
			if a != attr {
				unset = append(unset, a)
			}
		}
	}
	// An existing block for this id keeps its name.
	labels := []string{in.Name}
	for _, it := range res.Config.Items {
		if id, ok := it.ID(); ok && !it.Observed && id == in.ID {
			labels = []string{it.Name}
		}
	}
	return h.apply(edit.Upsert{BlockType: string(kind), Labels: labels, Set: set, Unset: unset, File: in.File})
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
			return attr, quote(n.ID), nil
		}
		return attr, string(n.Key), nil
	}
	return "", "", fmt.Errorf("no box %q; use a reference like vpc.main or a synced ID from list_resources", in)
}

type NoteInput struct {
	Name string `json:"name" jsonschema:"note name: lowercase letters, digits, - and _"`
	On   string `json:"on" jsonschema:"resource reference like service.api, or an ID"`
	Text string `json:"text"`
	File string `json:"file,omitempty" jsonschema:"file for a new block, default annotations.iw.hcl"`
}

func (h *handlers) addNote(_ context.Context, _ *mcp.CallToolRequest, in NoteInput) (*mcp.CallToolResult, EditOutput, error) {
	return h.apply(edit.Upsert{BlockType: string(lang.KindNote), Labels: []string{in.Name},
		Set: map[string]string{lang.AttrOn: refExpr(in.On), lang.AttrText: quote(in.Text)}, File: in.File})
}

type UpsertInput struct {
	BlockType string            `json:"block_type" jsonschema:"system, note, connection, external, any resource kind, target, or move"`
	Labels    []string          `json:"labels" jsonschema:"block labels, usually one name"`
	Target    string            `json:"target,omitempty" jsonschema:"put the block inside this target"`
	Set       map[string]string `json:"set,omitempty" jsonschema:"attribute -> HCL expression as text"`
	Unset     []string          `json:"unset,omitempty" jsonschema:"attributes to remove"`
	File      string            `json:"file,omitempty" jsonschema:"file for a new block, default annotations.iw.hcl"`
}

func (h *handlers) upsert(_ context.Context, _ *mcp.CallToolRequest, in UpsertInput) (*mcp.CallToolResult, EditOutput, error) {
	return h.apply(edit.Upsert{BlockType: in.BlockType, Labels: in.Labels, Target: in.Target, Set: in.Set, Unset: in.Unset, File: in.File})
}

type RemoveInput struct {
	BlockType string   `json:"block_type"`
	Labels    []string `json:"labels"`
	Target    string   `json:"target,omitempty" jsonschema:"the target that holds the block"`
}

func (h *handlers) remove(_ context.Context, _ *mcp.CallToolRequest, in RemoveInput) (*mcp.CallToolResult, EditOutput, error) {
	res, err := edit.Remove(h.dir, in.BlockType, in.Labels, in.Target)
	if err != nil {
		return nil, EditOutput{}, err
	}
	return nil, EditOutput{Result: res, Message: fmt.Sprintf("removed %s %s from %s", in.BlockType, strings.Join(in.Labels, " "), res.File)}, nil
}

type MoveInput struct {
	Target   string `json:"target"`
	Resource string `json:"resource" jsonschema:"reference like service.worker"`
	To       string `json:"to" jsonschema:"new box, like cluster.batch"`
}

func (h *handlers) addMove(_ context.Context, _ *mcp.CallToolRequest, in MoveInput) (*mcp.CallToolResult, EditOutput, error) {
	return h.apply(edit.Upsert{BlockType: lang.BlockMove, Target: in.Target,
		Set: map[string]string{lang.AttrRes: refExpr(in.Resource), lang.AttrTo: refExpr(in.To)}})
}

func (h *handlers) apply(u edit.Upsert) (*mcp.CallToolResult, EditOutput, error) {
	res, err := edit.Apply(h.dir, u)
	if err != nil {
		return nil, EditOutput{}, err
	}
	verb := "updated"
	if res.Created {
		verb = "created"
	}
	return nil, EditOutput{Result: res, Message: fmt.Sprintf("%s %s %s in %s", verb, u.BlockType, strings.Join(u.Labels, " "), res.File)}, nil
}

// quote renders s as an HCL string literal (escaping ${ and quotes).
func quote(s string) string {
	return string(hclwrite.TokensForValue(cty.StringVal(s)).Bytes())
}

// refExpr writes kind.name as a reference and anything else as a string.
func refExpr(s string) string {
	if refPattern.MatchString(s) {
		if _, ok := lang.SpecFor(lang.Kind(strings.SplitN(s, ".", 2)[0])); ok {
			return s
		}
	}
	return quote(s)
}

func diagLine(dir string, d *hcl.Diagnostic) string {
	if d.Subject == nil {
		return d.Summary + ": " + d.Detail
	}
	name := d.Subject.Filename
	if rel, err := filepath.Rel(dir, name); err == nil {
		name = rel
	}
	return fmt.Sprintf("%s:%d: %s: %s", name, d.Subject.Start.Line, d.Summary, d.Detail)
}
