package benchmark

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/model"
)

const (
	exampleCandidate = "../../examples/benchmark/candidate"
	exampleReference = "../../examples/benchmark/reference"
)

// write creates a map in a new temp dir: files maps relative path to content.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, dir string) Map {
	t.Helper()
	m, err := Load(dir, RoleCandidate)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const base = `
account "111122223333" {}
vpc "vpc-1" {
  account = "111122223333"
}
cluster "cl-1" {
  vpc = "vpc-1"
}
`

func grade(t *testing.T, cand, ref Map) Accuracy {
	t.Helper()
	a, err := Grade(cand, ref)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func svc(id string) string {
	return "service \"" + id + "\" {\n  cluster = \"cl-1\"\n}\n"
}

func conn(name, from, to, kind, via string) string {
	return "connection \"" + name + "\" {\n  from = \"" + from + "\"\n  to = \"" + to + "\"\n  kind = \"" + kind + "\"\n  via = \"" + via + "\"\n}\n"
}

func observedMap(obs string, hand string) map[string]string {
	files := map[string]string{"observed/a.iw": base + obs}
	files["main.iw"] = "infrawalk {}\n" + hand
	return files
}

func TestExampleFixture(t *testing.T) {
	rep, err := Run(exampleCandidate, exampleReference)
	if err != nil {
		t.Fatal(err)
	}
	a := rep.Accuracy
	if a.Resources.TP != 11 || a.Resources.FP != 1 || a.Resources.FN != 2 || a.Resources.Unexpected != 1 {
		t.Errorf("resources = %+v", a.Resources)
	}
	if a.Connections.TP != 7 || a.Connections.FP != 2 || a.Connections.FN != 1 {
		t.Errorf("connections = %+v", a.Connections)
	}
	if a.Placement != (Ratio{9, 10}) {
		t.Errorf("placement = %v", a.Placement)
	}
	if a.Impact.TP != 13 || a.Impact.FP != 1 || a.Impact.FN != 1 {
		t.Errorf("impact = %+v", a.Impact)
	}
	if rep.Candidate.Complete || rep.Candidate.Sources.Incomplete != 1 {
		t.Errorf("candidate sources = %+v", rep.Candidate.Sources)
	}
	if rep.Candidate.Resources.Automated != (Ratio{12, 13}) || rep.Candidate.Connections != (Ratio{9, 10}) || rep.Candidate.Permissions != (Ratio{1, 1}) {
		t.Errorf("candidate local = %+v", rep.Candidate)
	}
}

func TestOutputIsDeterministicAndHidesNames(t *testing.T) {
	var outs []string
	for i := 0; i < 2; i++ {
		rep, err := Run(exampleCandidate, exampleReference)
		if err != nil {
			t.Fatal(err)
		}
		var text, js bytes.Buffer
		if err := WriteText(&text, rep); err != nil {
			t.Fatal(err)
		}
		if err := WriteJSON(&js, rep); err != nil {
			t.Fatal(err)
		}
		if !json.Valid(js.Bytes()) {
			t.Fatal("invalid JSON")
		}
		outs = append(outs, text.String()+js.String())
	}
	if outs[0] != outs[1] {
		t.Error("output differs between runs")
	}
	for _, secret := range []string{"svc-", "db-demo", "111122223333", "demo-", "vpc-", "alb"} {
		if strings.Contains(outs[0], secret) {
			t.Errorf("output exposes %q", secret)
		}
	}
}

func TestHandWrittenChangesDoNotLeak(t *testing.T) {
	ref := load(t, write(t, observedMap(svc("s1")+svc("s2")+conn("c", "s1", "s2", "http", "env"), "")))
	plain := write(t, observedMap(svc("s1")+svc("s2"), ""))
	// Hand-written: a connection, a label, a parent move to the account, an extra resource.
	hand := write(t, observedMap(svc("s1")+svc("s2"),
		conn("c", "s1", "s2", "http", "manual")+
			"service \"one\" {\n  id = \"s1\"\n  title = \"Renamed\"\n  project = project.p\n}\n"+
			"project \"p\" {\n  account = \"111122223333\"\n}\n"+
			"bucket \"b\" {\n  account = \"111122223333\"\n}\n"+
			"target \"t\" {\n}\n"))
	a, b := grade(t, load(t, plain), ref), grade(t, load(t, hand), ref)
	if a != b {
		t.Errorf("hand-written parts changed the grade:\n%+v\n%+v", a, b)
	}
	if a.Connections.TP != 0 || a.Connections.FN != 1 || a.Placement != (Ratio{4, 4}) {
		t.Errorf("unexpected grade %+v", a)
	}
	// ... while the local diagnostic does see them.
	if got := Diagnose(load(t, hand)).Connections; got != (Ratio{0, 1}) {
		t.Errorf("hand connection should be manual: %v", got)
	}
}

func TestHandWrittenParentWinsLocallyButNotInGrade(t *testing.T) {
	ref := load(t, write(t, observedMap(svc("s1"), "")))
	cand := load(t, write(t, observedMap(svc("s1"), "project \"p\" {\n  account = \"111122223333\"\n}\nservice \"one\" {\n  id = \"s1\"\n  project = project.p\n}\n")))
	if n := cand.Model.Nodes; len(n) == 0 {
		t.Fatal("no nodes")
	}
	var moved bool
	for _, n := range cand.Model.Nodes {
		if n.ID == "s1" && n.Parent == model.NodeKey("project.p") {
			moved = true
		}
	}
	if !moved {
		t.Fatal("test setup: hand-written parent did not win in the merged model")
	}
	// vpc, cluster and s1 all sit where the reference says: the move to the project is ignored.
	if g := grade(t, cand, ref); g.Placement != (Ratio{3, 3}) {
		t.Errorf("placement leaked hand-written parent: %v", g.Placement)
	}
}

func TestDedupeTriples(t *testing.T) {
	obs := svc("s1") + svc("s2") +
		conn("one", "s1", "s2", "http", "env") +
		conn("two", "s1", "s2", "http", "route") + // same triple, other name
		conn("three", "s1", "s2", "sql", "env") + // other kind: separate
		conn("four", "s2", "s1", "http", "env") // reversed: separate
	m := load(t, write(t, observedMap(obs, "")))
	if got := Diagnose(m).Connections; got != (Ratio{3, 3}) {
		t.Errorf("connections = %v, want 3/3", got)
	}
	g := grade(t, m, m)
	if g.Connections.TP != 3 || g.Connections.FP != 0 || g.Connections.FN != 0 {
		t.Errorf("self grade = %+v", g.Connections)
	}
}

func TestPermissionsSeparate(t *testing.T) {
	obs := svc("s1") + svc("s2") +
		conn("p1", "s1", "s2", "network_allow", "security_group") +
		conn("p2", "s1", "s2", "network_allow", "nat_ip")
	l := Diagnose(load(t, write(t, observedMap(obs, conn("h", "s2", "s1", "network_allow", "manual")))))
	if l.Connections != (Ratio{0, 0}) {
		t.Errorf("network_allow leaked into connections: %v", l.Connections)
	}
	if l.Permissions != (Ratio{1, 2}) {
		t.Errorf("permissions = %v, want 1/2", l.Permissions)
	}
	g := grade(t, load(t, write(t, observedMap(obs, ""))), load(t, write(t, observedMap(obs, ""))))
	if g.Connections.TP+g.Connections.FP+g.Connections.FN != 0 {
		t.Errorf("permissions graded as connections: %+v", g.Connections)
	}
}

func TestNoReference(t *testing.T) {
	rep, err := Run(write(t, observedMap(svc("s1"), "")), "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Graded {
		t.Error("graded without reference")
	}
	var js, text bytes.Buffer
	_ = WriteJSON(&js, rep)
	_ = WriteText(&text, rep)
	var out map[string]json.RawMessage
	if err := json.Unmarshal(js.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if string(out["accuracy"]) != "null" || string(out["reference"]) != "null" {
		t.Errorf("accuracy/reference = %s / %s", out["accuracy"], out["reference"])
	}
	if !strings.Contains(text.String(), "not graded") || strings.Contains(text.String(), "precision") {
		t.Errorf("text claims accuracy:\n%s", text.String())
	}
}

func TestNullsWhenDenominatorIsZero(t *testing.T) {
	empty := load(t, write(t, observedMap("", "")))
	g := grade(t, empty, empty)
	if g.Connections.Precision.Defined() || g.Connections.Recall.Defined() || g.Connections.F1.Defined() {
		t.Errorf("ratios should be undefined: %+v", g.Connections)
	}
	if g.Impact.F1.Defined() {
		t.Error("impact should be undefined")
	}
	if !g.Resources.Coverage.Defined() { // account, vpc, cluster exist on both sides
		t.Error("coverage should be defined")
	}
	b, _ := json.Marshal(g.Connections.F1)
	if string(b) != `{"num":0,"den":0,"value":null}` {
		t.Errorf("json = %s", b)
	}
	if (Ratio{}).String() != "N/A" {
		t.Error("text should be N/A")
	}
	rep := Report{Graded: true, Accuracy: g}
	var text bytes.Buffer
	_ = WriteText(&text, rep)
	if !strings.Contains(text.String(), "N/A") {
		t.Error("text lacks N/A")
	}
}

func TestF1Formula(t *testing.T) {
	if r := f1(2, 1, 3); r != (Ratio{4, 8}) {
		t.Errorf("f1 = %v", r)
	}
	if r := (Ratio{7, 9}).String(); r != "7/9 = 77.8%" {
		t.Errorf("string = %q", r)
	}
	b, _ := json.Marshal(Ratio{1, 3})
	if string(b) != `{"num":1,"den":3,"value":0.3333333333333333}` {
		t.Errorf("json = %s", b)
	}
}

func TestInvalidInputs(t *testing.T) {
	good := write(t, observedMap(svc("s1"), ""))
	bad := write(t, map[string]string{"main.iw": "this is not { valid hcl SECRETVALUE\n"})
	missing := filepath.Join(t.TempDir(), "no-such-dir-xyz")
	empty := t.TempDir()
	file := filepath.Join(good, "main.iw")

	for _, tc := range []struct {
		name, cand, ref string
		role            Role
	}{
		{"bad candidate", bad, "", RoleCandidate},
		{"missing candidate", missing, "", RoleCandidate},
		{"empty candidate", empty, "", RoleCandidate},
		{"file candidate", file, "", RoleCandidate},
		{"bad reference", good, bad, RoleReference},
		{"missing reference", good, missing, RoleReference},
	} {
		_, err := Run(tc.cand, tc.ref)
		var inv *InvalidError
		if !errors.As(err, &inv) || inv.Role != tc.role {
			t.Errorf("%s: err = %v", tc.name, err)
			continue
		}
		for _, leak := range []string{good, bad, missing, "SECRETVALUE", "no-such-dir"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%s: error echoes %q: %v", tc.name, leak, err)
			}
		}
	}
}

func TestIdentityFallsBackToKey(t *testing.T) {
	withID := model.Node{Kind: "service", Key: "service.a", ID: "x"}
	noID := model.Node{Kind: "service", Key: "service.a"}
	other := model.Node{Kind: "database", Key: "service.a", ID: "x"}
	if identity(withID) == identity(noID) || identity(withID) == identity(other) {
		t.Error("identity must separate id, key and kind")
	}
	if identity(noID) != identity(model.Node{Kind: "service", Key: "service.a"}) {
		t.Error("ID-less nodes must match by kind and key")
	}
}

func TestCyclesTerminate(t *testing.T) {
	obs := svc("a") + svc("b") + svc("c") +
		conn("ab", "a", "b", "http", "env") + conn("ba", "b", "a", "http", "env") + conn("bc", "b", "c", "http", "env")
	m := load(t, write(t, observedMap(obs, "")))
	pairs := newGraph(m.Model, interner{}).impact()
	// c fails -> b, a; b fails -> a; a fails -> b. No self pairs.
	if len(pairs) != 4 {
		t.Errorf("pairs = %d, want 4: %v", len(pairs), pairs)
	}
	for p := range pairs {
		if p[0] == p[1] {
			t.Errorf("self pair %v", p)
		}
	}
}

func TestImpactDirections(t *testing.T) {
	obs := svc("prod") + svc("cons") + svc("db") + svc("dep") + svc("net") +
		"queue \"q\" {\n  account = \"111122223333\"\n}\n" +
		conn("p", "prod", "q", "queue", "env") + // producer -> queue: normal
		conn("c", "q", "cons", "queue", "trigger") + // queue -> consumer: reversed
		conn("d", "prod", "db", "sql", "env") +
		conn("x1", "dep", "db", "deploy", "workflow") + // excluded
		conn("x2", "net", "db", "network_allow", "security_group") + // excluded
		conn("x3", "net", "db", "dns", "dns") + // excluded
		conn("x4", "net", "db", "secret", "secret_ref") // excluded
	m := load(t, write(t, observedMap(obs, "")))
	g := newGraph(m.Model, interner{})
	id := func(kind, name string) int32 {
		for _, n := range m.Model.Nodes {
			if n.ID == name {
				return g.in.id(identity(n))
			}
		}
		t.Fatalf("no %s %s", kind, name)
		return 0
	}
	pairs := g.impact()
	want := [][2]int32{
		{id("queue", "q"), id("service", "prod")},
		{id("queue", "q"), id("service", "cons")},
		{id("database", "db"), id("service", "prod")},
	}
	for _, w := range want {
		if !pairs[w] {
			t.Errorf("missing pair %v", w)
		}
	}
	if len(pairs) != len(want) {
		t.Errorf("pairs = %d, want %d", len(pairs), len(want))
	}
}

func TestSharedLoadBalancerHostConstraint(t *testing.T) {
	obs := svc("sa") + svc("sb") + `
load_balancer "lb" {
  vpc = "vpc-1"
  listener {
    port = 443
    protocol = "HTTPS"
    rule {
      host = "a.demo.example"
      forward = "sa"
    }
    rule {
      host = "b.demo.example"
      forward = "sb"
    }
  }
}
dns_record "dns-a" {
  account = "111122223333"
  record  = "a.demo.example"
}
dns_record "dns-b" {
  account = "111122223333"
  record  = "b.demo.example"
}
` + conn("la", "lb", "sa", "http", "alb_rule") + conn("lb", "lb", "sb", "http", "alb_rule") +
		conn("da", "dns-a", "lb", "http", "dns") + conn("db", "dns-b", "lb", "http", "dns")
	m := load(t, write(t, observedMap(obs, "")))
	g := newGraph(m.Model, interner{})
	pairs := g.impact()
	ids := map[string]int32{}
	for _, n := range m.Model.Nodes {
		ids[n.ID] = g.in.id(identity(n))
	}
	for _, w := range [][2]string{{"sa", "lb"}, {"sa", "dns-a"}, {"sb", "lb"}, {"sb", "dns-b"}, {"lb", "dns-a"}, {"lb", "dns-b"}} {
		if !pairs[[2]int32{ids[w[0]], ids[w[1]]}] {
			t.Errorf("missing %v", w)
		}
	}
	for _, w := range [][2]string{{"sa", "dns-b"}, {"sb", "dns-a"}} {
		if pairs[[2]int32{ids[w[0]], ids[w[1]]}] {
			t.Errorf("host constraint ignored: %v", w)
		}
	}
}

func TestMissingSources(t *testing.T) {
	files := observedMap("", "source \"aws\" \"demo\" {\n  profile = \"demo\"\n  regions = [\"ap-northeast-2\"]\n}\n")
	delete(files, "observed/a.iw") // no observed resources at all
	l := Diagnose(load(t, write(t, files)))
	if l.Sources.Declared != 1 || l.Sources.Missing != 1 || l.Complete {
		t.Errorf("sources = %+v complete=%v", l.Sources, l.Complete)
	}
}

const sharedLB = `
load_balancer "lb" {
  vpc = "vpc-1"
  listener {
    port = 443
    protocol = "HTTPS"
    rule {
      host = "a.demo.example"
      forward = "sa"
    }
  }
}
`

func TestSharedLoadBalancerLinkWithoutHost(t *testing.T) {
	obs := svc("sa") + svc("env-caller") + svc("manual-caller") + sharedLB +
		conn("la", "lb", "sa", "http", "alb_rule") +
		conn("e", "env-caller", "lb", "http", "env") +
		conn("m", "manual-caller", "lb", "http", "manual")
	m := load(t, write(t, observedMap(obs, "")))
	g := newGraph(m.Model, interner{})
	pairs := g.impact()
	ids := map[string]int32{}
	for _, n := range m.Model.Nodes {
		ids[n.ID] = g.in.id(identity(n))
	}
	// Same as World: an env endpoint without a host is not placed behind a known rule.
	if pairs[[2]int32{ids["sa"], ids["env-caller"]}] {
		t.Error("env link without host passed a rule with a known host")
	}
	if !pairs[[2]int32{ids["sa"], ids["manual-caller"]}] {
		t.Error("explicit link without host should still count")
	}
	if !pairs[[2]int32{ids["lb"], ids["env-caller"]}] {
		t.Error("load balancer failure should still reach the env caller")
	}
}

func TestUngradableCandidate(t *testing.T) {
	ref := load(t, write(t, observedMap(svc("s1"), "")))
	// The observed connection reaches a service that only a hand-written block declares.
	files := observedMap(svc("s1")+conn("c", "s1", "manual-svc", "http", "env"),
		"service \"m\" {\n  id = \"manual-svc\"\n  cluster = \"cl-1\"\n}\n")
	dir := write(t, files)
	cand := load(t, dir) // the merged map is valid
	_, err := Grade(cand, ref)
	var ung *UngradableError
	if !errors.As(err, &ung) || ung.Errors+ung.Warnings == 0 {
		t.Fatalf("err = %v, want UngradableError", err)
	}
	for _, leak := range []string{"manual-svc", "s1", dir} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("error echoes %q: %v", leak, err)
		}
	}
	if rep, err := Run(dir, write(t, observedMap(svc("s1"), ""))); err == nil || rep.Graded {
		t.Errorf("graded despite the error: %v", err)
	}
	// Without a reference the same map still gets its diagnostic.
	rep, err := Run(dir, "")
	if err != nil || rep.Graded {
		t.Errorf("no-reference run: graded=%v err=%v", rep.Graded, err)
	}
}

func TestMissingSourcesPerProvider(t *testing.T) {
	sources := "source \"aws\" \"a\" {\n  profile = \"demo\"\n  regions = [\"ap-northeast-2\"]\n}\n" +
		"source \"cloudflare\" \"cf\" {\n  token_env = \"DEMO_TOKEN\"\n}\n"
	// Only an AWS account was observed: Cloudflare is still missing.
	l := Diagnose(load(t, write(t, observedMap("", sources))))
	if l.Sources.Declared != 2 || l.Sources.Missing != 1 || l.Complete {
		t.Errorf("sources = %+v complete=%v", l.Sources, l.Complete)
	}
	// A plugin account (provider attribute) makes that provider present.
	both := observedMap("account \"acct-cf\" {\n  provider = \"cloudflare\"\n}\n", sources)
	l = Diagnose(load(t, write(t, both)))
	if l.Sources.Missing != 0 || !l.Complete {
		t.Errorf("sources = %+v complete=%v", l.Sources, l.Complete)
	}
}

func TestIncompleteSourcesAreDistinct(t *testing.T) {
	status := func(skipped string) string {
		return "sync_status \"demo\" {\n  type = \"aws\"\n  account = \"111122223333\"\n  skipped = [" + skipped + "]\n}\n"
	}
	files := observedMap(status(`"r1: no access", "r2: no access"`)+status(`"r2: no access", "r3: no access"`), "")
	l := Diagnose(load(t, write(t, files)))
	if l.Sources.Incomplete != 1 || l.Sources.Skipped != 3 || l.Complete {
		t.Errorf("sources = %+v", l.Sources)
	}
}
