package mcpserver

import (
	"context"
	"encoding/json"
	"github.com/catchmeif404/infrawalk/internal/space"
	"github.com/catchmeif404/infrawalk/internal/testutil"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const albARN = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:loadbalancer/app/demo-alb/0f1e2d3c4b5a6978"

// copyDemo copies examples/demo so edits do not touch the repository.
func copyDemo(t *testing.T) string {
	t.Helper()
	return testutil.Demo(t)
}

func connect(t *testing.T, dir string) *mcp.ClientSession {
	t.Helper()
	return connectServer(t, New(dir, "test", io.Discard))
}

func connectServer(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call[T any](t *testing.T, cs *mcp.ClientSession, name string, args any) (T, *mcp.CallToolResult) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out T
	if !res.IsError {
		raw, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return out, res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestToolsListed(t *testing.T) {
	cs := connect(t, copyDemo(t))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"overview": false, "list_resources": false, "get_resource": false, "validate": false, "plan": false,
		"sync": false, "annotate": false, "add_note": false, "upsert_block": false, "remove_block": false, "add_move": false, "connect": false}
	prompts, err := cs.ListPrompts(context.Background(), nil)
	if err != nil || len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != "complete_map" {
		t.Errorf("prompts: %v %+v", err, prompts)
	}
	for _, tool := range res.Tools {
		want[tool.Name] = true
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("tool %s missing", name)
		}
	}
}

func TestReadTools(t *testing.T) {
	cs := connect(t, copyDemo(t))
	o, _ := call[Overview](t, cs, "overview", map[string]any{})
	if o.Counts["service"] != 4 || len(o.Targets) != 1 || len(o.Errors) != 0 || o.Unnamed == 0 {
		t.Errorf("overview: %+v", o)
	}
	l, _ := call[ListOutput](t, cs, "list_resources", map[string]any{"kind": "database", "query": "orders"})
	if len(l.Items) != 1 || l.Items[0].Key != "database.main" {
		t.Errorf("list_resources: %+v", l)
	}
	r, _ := call[Resource](t, cs, "get_resource", map[string]any{"ref": "service.api"})
	if r.Title != "Store API" || len(r.Incoming) == 0 || len(r.Outgoing) == 0 || r.Credentials == nil {
		t.Errorf("get_resource: %+v", r)
	}
	byID, _ := call[Resource](t, cs, "get_resource", map[string]any{"ref": albARN})
	if byID.Kind != "load_balancer" {
		t.Errorf("get_resource by ID: %+v", byID)
	}
	// The demo lists four AWS resources nobody named yet (the Lambda and the queue are named by hand).
	if o.ListedOnly != 4 {
		t.Errorf("listed only %d, want 4", o.ListedOnly)
	}
	u, _ := call[ListOutput](t, cs, "list_resources", map[string]any{"listed_only": true})
	if len(u.Items) != 4 {
		t.Errorf("list listed_only: %+v", u.Items)
	}
	pr, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "complete_map", Arguments: map[string]string{"sources": "app/"}})
	if err != nil || len(pr.Messages) != 1 {
		t.Fatalf("complete_map: %v", err)
	}
	if txt := pr.Messages[0].Content.(*mcp.TextContent).Text; !strings.Contains(txt, "4 resource(s)") || !strings.Contains(txt, "Read app/") || !strings.Contains(txt, "cloudfront:distribution") {
		t.Errorf("complete_map text:\n%s", txt)
	}
	p, _ := call[map[string]any](t, cs, "plan", map[string]any{})
	if p["synced"] != true {
		t.Errorf("plan: %+v", p)
	}
}

func TestEditTools(t *testing.T) {
	dir := copyDemo(t)
	cs := connect(t, dir)

	e, res := call[EditOutput](t, cs, "annotate", map[string]any{"id": albARN, "name": "edge", "title": "Edge ALB", "system": "platform"})
	if res.IsError || !e.Created || e.File != "annotations.iw" {
		t.Fatalf("annotate: %s %+v", text(res), e)
	}
	// A resource sync only listed is moved into its VPC; a box it cannot sit in is refused.
	const table = "arn:aws:dynamodb:ap-northeast-2:111122223333:table/demo-carts"
	_, res = call[EditOutput](t, cs, "annotate", map[string]any{"id": table, "name": "carts", "in": "cluster.core"})
	if !res.IsError || !strings.Contains(text(res), "cannot sit in a cluster") {
		t.Errorf("wrong box was accepted: %s", text(res))
	}
	_, res = call[EditOutput](t, cs, "annotate", map[string]any{"id": table, "name": "carts", "title": "Carts", "in": "vpc.main"})
	if res.IsError {
		t.Fatalf("annotate in: %s", text(res))
	}
	placed, _ := call[Resource](t, cs, "get_resource", map[string]any{"ref": "database.carts"})
	// connect takes plain text: references stay references, IDs are quoted, the label is made up.
	c, res := call[EditOutput](t, cs, "connect", map[string]any{"from": "service.api", "to": "database.carts", "kind": "kv", "note": "config.env.example: CARTS_TABLE"})
	if res.IsError || c.Message != "created connection api_to_carts in annotations.iw" {
		t.Fatalf("connect: %s", text(res))
	}
	c, res = call[EditOutput](t, cs, "connect", map[string]any{"from": "database.carts", "to": albARN, "kind": "other"})
	if res.IsError || !strings.Contains(c.Message, "carts_to_edge_alb") {
		t.Errorf("ID end not named by its title: %s", text(res))
	}
	if _, res = call[EditOutput](t, cs, "connect", map[string]any{"from": "service.api", "to": albARN, "kind": "rpc"}); !res.IsError {
		t.Error("unknown kind was accepted")
	}
	api, _ := call[Resource](t, cs, "get_resource", map[string]any{"ref": "service.api"})
	found := false
	for _, l := range api.Outgoing {
		found = found || (l.Key == "database.carts" && l.Via == "manual")
	}
	if !found {
		t.Errorf("connection to database.carts missing: %+v", api.Outgoing)
	}
	if !strings.HasPrefix(placed.Box, "vpc.main") {
		t.Errorf("carts box %q, want one inside vpc.main", placed.Box)
	}
	_, res = call[EditOutput](t, cs, "add_note", map[string]any{"name": "edge-tls", "on": "load_balancer.edge", "text": "TLS ends here; certs renew via ACM."})
	if res.IsError {
		t.Fatalf("add_note: %s", text(res))
	}
	r, _ := call[Resource](t, cs, "get_resource", map[string]any{"ref": "load_balancer.edge"})
	if r.Title != "Edge ALB" || r.Origin != "named" || len(r.Notes) != 1 {
		t.Errorf("annotated resource: %+v", r)
	}

	// A broken edit is refused and leaves the files valid.
	_, res = call[EditOutput](t, cs, "upsert_block", map[string]any{"block_type": "note", "labels": []string{"bad"}, "set": map[string]string{"on": "service.nope", "text": `"x"`}})
	if !res.IsError || !strings.Contains(text(res), "No service named") {
		t.Errorf("broken edit was not refused: %s", text(res))
	}
	// Secret values are refused before anything is written.
	_, res = call[EditOutput](t, cs, "add_note", map[string]any{"name": "leak", "on": "service.api", "text": "see https://b.example/k?X-Amz-Signature=abc"})
	if !res.IsError {
		t.Error("secret value was accepted")
	}
	_, res = call[EditOutput](t, cs, "add_move", map[string]any{"target": "split-batch", "resource": "service.web", "to": "cluster.batch"})
	if res.IsError {
		t.Fatalf("add_move: %s", text(res))
	}
	v, _ := call[ValidateOutput](t, cs, "validate", map[string]any{})
	if !v.Valid {
		t.Errorf("files invalid after edits: %v", v.Errors)
	}
	targets, _ := os.ReadFile(filepath.Join(dir, "targets.iw"))
	if !strings.Contains(string(targets), "resource = service.web") || !strings.Contains(string(targets), "# A planned state") {
		t.Errorf("move not added to the existing target file with comments kept:\n%s", targets)
	}
	_, res = call[EditOutput](t, cs, "remove_block", map[string]any{"block_type": "note", "labels": []string{"edge-tls"}})
	if res.IsError {
		t.Fatalf("remove_block: %s", text(res))
	}
}

func TestSpaceTools(t *testing.T) {
	dir := copyDemo(t)
	cs := connect(t, dir)
	info, res := call[space.Info](t, cs, "new_space", map[string]any{"title": "Cost cut"})
	if res.IsError || info.Name != "cost-cut" || !info.BasedOnCurrent {
		t.Fatalf("new_space: %s %+v", text(res), info)
	}
	list, _ := call[SpacesOutput](t, cs, "list_spaces", map[string]any{})
	if len(list.Spaces) != 1 {
		t.Fatalf("list_spaces: %+v", list)
	}
	storeBefore, _ := os.ReadFile(filepath.Join(dir, "store.iw"))
	_, res = call[EditOutput](t, cs, "upsert_block", map[string]any{"space": "cost-cut", "block_type": "cluster", "labels": []string{"batch"},
		"set": map[string]string{"title": `"Batch"`, "vpc": "vpc.main"}})
	if res.IsError {
		t.Fatalf("upsert_block in a space: %s", text(res))
	}
	_, res = call[EditOutput](t, cs, "add_note", map[string]any{"space": "cost-cut", "name": "why", "on": "cluster.batch", "text": "Cheaper spot capacity."})
	if res.IsError {
		t.Fatalf("add_note in a space: %s", text(res))
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "store.iw")); string(after) != string(storeBefore) {
		t.Error("an edit in a space changed the current map")
	}
	spaceMap, _ := os.ReadFile(filepath.Join(dir, "spaces", "cost-cut", "annotations.iw"))
	if !strings.Contains(string(spaceMap), `cluster "batch"`) {
		t.Errorf("space file:\n%s", spaceMap)
	}
	_, res = call[EditOutput](t, cs, "add_note", map[string]any{"space": "../x", "name": "n", "on": "service.api", "text": "x"})
	if !res.IsError {
		t.Error("a space name outside spaces/ was accepted")
	}
}

func TestLocalReadOnlyTools(t *testing.T) {
	cs := connectServer(t, newServer(copyDemo(t), "test", io.Discard, true))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"overview": true, "get_resource": true, "list_resources": true, "list_spaces": true, "validate": true}
	for _, tool := range res.Tools {
		if !want[tool.Name] {
			t.Errorf("unexpected tool %s", tool.Name)
		}
		delete(want, tool.Name)
	}
	if len(want) > 0 {
		t.Errorf("missing tools %v", want)
	}
}
