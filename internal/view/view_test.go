package view_test

import (
	"github.com/catchmeif404/infrawalk/internal/testutil"
	"path/filepath"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/catchmeif404/infrawalk/internal/view"
)

func demo(t *testing.T) view.Document {
	t.Helper()
	res := validate.Run(filepath.Join("..", "..", "examples", "demo"))
	if res.Diags.HasErrors() {
		t.Fatal(res.Diags.Error())
	}
	return view.Build("demo", res.Model)
}

func index(s view.Scene) (map[string]view.Box, map[string]view.Node, map[string]view.Edge) {
	boxes, nodes, edges := map[string]view.Box{}, map[string]view.Node{}, map[string]view.Edge{}
	for _, b := range s.Boxes {
		boxes[b.ID] = b
	}
	for _, n := range s.Nodes {
		nodes[n.Key] = n
	}
	for _, e := range s.Edges {
		edges[e.ID] = e
	}
	return boxes, nodes, edges
}

func TestCurrentPlacement(t *testing.T) {
	doc := demo(t)
	boxes, nodes, _ := index(doc.Current)

	for key, box := range map[string]string{
		"service.api":    "cluster.core",
		"database.main":  "vpc.main/private",
		"cache.sessions": "vpc.main/private",
		`load_balancer["arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:loadbalancer/app/demo-alb/0f1e2d3c4b5a6978"]`: "vpc.main/public",
		"bucket.assets":   `account["111122223333"]/global`,
		"external.github": "outside",
		`service["railway:project/prj-0001/service/svc-search"]`:                       `project["railway:project/prj-0001"]`,
		`bucket["supabase:project/abcdefghijklmnopqrst/bucket/avatars"]`:               "project.reviews",
		`function["cloudflare:0123456789abcdef0123456789abcdef:worker/demo-edge-api"]`: `account["0123456789abcdef0123456789abcdef"]/global`,
	} {
		if got := nodes[key].Box; got != box {
			t.Errorf("%s is in %q, want %q", key, got, box)
		}
	}
	for id, parent := range map[string]string{
		"vpc.main":         `account["111122223333"]`,
		"vpc.main/private": "vpc.main",
		"cluster.core":     "vpc.main/private",
	} {
		if got := boxes[id].Parent; got != parent {
			t.Errorf("box %s has parent %q, want %q", id, got, parent)
		}
	}
	api := nodes["service.api"]
	if api.Title != "Store API" || api.Credentials == nil || api.Credentials.TaskRole != "demo-api-task" || len(api.Notes) != 1 {
		t.Errorf("service.api panel is wrong: %+v", api.Info)
	}
	if len(api.SecurityGroups) != 1 || len(api.SecurityGroups[0].Inbound) != 1 || api.SecurityGroups[0].Inbound[0].From != "demo-alb" {
		t.Errorf("service.api security groups are wrong: %+v", api.SecurityGroups)
	}
}

func TestTargetScene(t *testing.T) {
	res := validate.Run(testutil.Demo(t))
	doc := view.Build("demo", res.Model)
	if len(doc.Targets) != 1 {
		t.Fatalf("want 1 target, got %d", len(doc.Targets))
	}
	boxes, nodes, edges := index(doc.Targets[0])
	if nodes["cache.sessions"].Change != view.ChangeRemoved {
		t.Error("cache.sessions should be removed in the target")
	}
	if w := nodes["service.worker"]; w.Change != view.ChangeMoved || w.Box != "cluster.batch" {
		t.Errorf("service.worker should move to cluster.batch, got %+v", w)
	}
	if b := boxes["cluster.batch"]; b.Change != view.ChangeAdded {
		t.Errorf("cluster.batch should be a new box, got %+v", b)
	}
	if nodes["cache.sessions-v2"].Change != view.ChangeAdded {
		t.Error("cache.sessions-v2 should be added")
	}
	if edges["connection.api-to-sessions-v2"].Change != view.ChangeAdded {
		t.Error("the new connection should be marked added")
	}
	// The current scene is unchanged by the target.
	_, cur, _ := index(doc.Current)
	if cur["service.worker"].Box != "cluster.core" || cur["cache.sessions"].Change != view.ChangeNone {
		t.Error("the target leaked into the current scene")
	}
}

func TestProviderNeutralPlacement(t *testing.T) {
	res := validate.Run(filepath.Join("..", "validate", "testdata", "cases", "provider-neutral"))
	if res.Diags.HasErrors() {
		t.Fatal(res.Diags.Error())
	}
	boxes, nodes, _ := index(view.Build("p", res.Model).Current)
	for key, box := range map[string]string{
		"database.app-db":  "project.app",
		"database.edge-db": "account.edge/global",
		"function.api":     "account.edge/global",
		"kv.sessions":      "account.edge/global",
	} {
		if got := nodes[key].Box; got != box {
			t.Errorf("%s is in %q, want %q", key, got, box)
		}
	}
	if b := boxes["project.app"]; b.Kind != view.BoxProject || b.Parent != "account.data" {
		t.Errorf("project box: %+v", b)
	}
	if boxes["account.edge"].Provider != "cloudflare" || boxes["account.data"].Provider != "supabase" {
		t.Errorf("providers: %q %q", boxes["account.edge"].Provider, boxes["account.data"].Provider)
	}
	if fn := nodes["function.api"]; len(fn.Details) == 0 {
		t.Errorf("function details missing: %+v", fn.Info)
	}
}

func TestHealthOf(t *testing.T) {
	for in, want := range map[string]view.Health{
		"SUCCESS": view.HealthOK, "ACTIVE_HEALTHY": view.HealthOK, "failed": view.HealthFailed, "CRASHED": view.HealthFailed,
		"building": view.HealthPending, "": view.HealthUnknown, "whatever": view.HealthUnknown,
	} {
		if got := view.HealthOf(in); got != want {
			t.Errorf("HealthOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlacement(t *testing.T) {
	p := view.Placement()
	has := func(box, kind string) bool {
		for _, k := range p[box] {
			if k == kind {
				return true
			}
		}
		return false
	}
	if !has("vpc", "cluster") || has("account", "cluster") || has("", "cluster") {
		t.Errorf("a cluster sits only in a VPC: %v", p)
	}
	if !has("cluster", "service") || !has("", "account") || !has("account", "bucket") {
		t.Errorf("placement misses common cases: %v", p)
	}
}
