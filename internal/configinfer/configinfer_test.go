package configinfer

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/model"
	"github.com/hashicorp/hcl/v2/hclparse"
)

const (
	arnMain  = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-main"
	arnOther = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-other"
	host     = "demo-main.abcdef123456.ap-northeast-2.rds.amazonaws.com"
	secretPW = "hunter2-do-not-leak"
)

const fixture = `
account "acct" {
  id = "111122223333"
}
vpc "v" {
  account = account.acct
}
cluster "c" {
  vpc = vpc.v
}
service "api" {
  cluster = cluster.c
  id    = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api"
  title = "Demo API"
}
service "twin_a" {
  cluster = cluster.c
  title = "Twin"
}
service "twin_b" {
  cluster = cluster.c
  title = "Twin"
}
function "thumbs" {
  vpc = vpc.v
  id    = "arn:aws:lambda:ap-northeast-2:111122223333:function:demo-thumbs"
  title = "Thumbs"
}
database "main" {
  vpc = vpc.v
  id    = "` + arnMain + `"
  title = "demo-main"
}
database "other" {
  vpc = vpc.v
  id    = "` + arnOther + `"
  title = "demo-other"
}
bucket "assets" {
  account = account.acct
  id    = "arn:aws:s3:::demo-assets-111122223333"
  title = "demo-assets-111122223333"
}
`

func loadModel(t *testing.T, src string) model.Model {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.iw"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, diags := lang.Load(dir)
	if diags.HasErrors() {
		t.Fatalf("fixture: %v", diags)
	}
	m, diags := model.Build(cfg)
	if diags.HasErrors() {
		t.Fatalf("fixture: %v", diags)
	}
	return m
}

func write(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(t *testing.T, m model.Model, owner, file string) Report {
	t.Helper()
	r, err := Run(m, []Spec{{Selector: owner, File: file}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSpringYAMLDefinite(t *testing.T) {
	m := loadModel(t, fixture)
	f := write(t, "application.yml", `
spring:
  datasource:
    url: jdbc:postgresql://`+host+`:5432/demo_main_schema
    username: admin
    password: `+secretPW+`
aws:
  s3:
    bucket-name: demo-assets-111122223333
`)
	r := run(t, m, "service.api", f)
	if len(r.Findings) != 2 || r.Definite != 1 || r.Review != 1 {
		t.Fatalf("report: %+v", r)
	}
	for _, fd := range r.Findings {
		switch fd.Kind {
		case "sql":
			if fd.Status != StatusReview || fd.Class != ClassRDSHost || fd.Target.Key != "database.main" {
				t.Errorf("sql: %+v", fd)
			}
		case "s3":
			if fd.Status != StatusDefinite || fd.Class != ClassS3Name {
				t.Errorf("s3: %+v", fd)
			}
		}
	}
	var buf bytes.Buffer
	_ = WriteJSON(&buf, r)
	_ = WriteText(&buf, r)
	_ = WriteHCL(&buf, r)
	for _, bad := range []string{secretPW, "admin", "application.yml", "demo_main_schema", host, "5432"} {
		if strings.Contains(buf.String(), bad) {
			t.Errorf("output leaks %q", bad)
		}
	}
}

func TestOwnerSelectors(t *testing.T) {
	m := loadModel(t, fixture)
	for _, sel := range []string{"service.api", "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api", "Demo API", "Thumbs"} {
		if _, err := findOwner(m.Nodes, sel); err != nil {
			t.Errorf("%q: %v", sel, err)
		}
	}
	for _, sel := range []string{"Twin", "demo-main", "database.main", "missing", ""} {
		if _, err := findOwner(m.Nodes, sel); err == nil {
			t.Errorf("%q should fail", sel)
		}
	}
}

func TestARNAndJSONAndProperties(t *testing.T) {
	m := loadModel(t, fixture)
	j := write(t, "app.json", `{"database": {"arn": "`+arnMain+`"}, "s3": {"url": "s3://demo-assets-111122223333/uploads/"}}`)
	r := run(t, m, "Thumbs", j)
	if r.Definite != 2 || r.Review != 0 {
		t.Fatalf("%+v", r)
	}
	p := write(t, "app.properties", "# c\nspring.datasource.url=jdbc:mysql://"+host+"/db\ns3.bucket-url=https://demo-assets-111122223333.s3.ap-northeast-2.amazonaws.com/x\n")
	r = run(t, m, "Thumbs", p)
	if r.Definite != 1 || r.Review != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestS3Forms(t *testing.T) {
	ix := newIndex(loadModel(t, fixture).Nodes)
	ok := []string{
		"demo-assets-111122223333", "s3://demo-assets-111122223333", "s3a://demo-assets-111122223333/p",
		"arn:aws:s3:::demo-assets-111122223333",
		"https://demo-assets-111122223333.s3.amazonaws.com/k",
		"https://demo-assets-111122223333.s3.ap-northeast-2.amazonaws.com",
		"https://s3.ap-northeast-2.amazonaws.com/demo-assets-111122223333/k",
	}
	for _, v := range ok {
		if _, m, rej := ix.s3(v); !m || rej != "" {
			t.Errorf("%q should match (%q)", v, rej)
		}
	}
	spoof := []string{
		"https://demo-assets-111122223333.s3.amazonaws.com.evil.example/k",
		"https://evil.example/demo-assets-111122223333",
		"https://evil.example/s3.amazonaws.com/demo-assets-111122223333",
		"https://demo-assets-111122223333.evil-s3.amazonaws.com.example",
		"https://x@demo-assets-111122223333.s3.amazonaws.com/",
		"https://demo-assets-111122223333.s3.amazonaws.com/?X-Amz-Signature=abc",
		"demo-assets", "Demo-Assets-111122223333", "ftp://demo-assets-111122223333",
	}
	for _, v := range spoof {
		if _, m, _ := ix.s3(v); m {
			t.Errorf("%q must not match", v)
		}
	}
}

func TestHostMatchingRules(t *testing.T) {
	ix := newIndex(loadModel(t, fixture).Nodes)
	cases := map[string]bool{
		host: true,
		"DEMO-MAIN.ABCDEF123456.AP-NORTHEAST-2.RDS.AMAZONAWS.COM":                true,
		"demo-main.abcdef123456.us-east-1.rds.amazonaws.com":                     false, // other region
		host + ".evil.example":                                                   false,
		"evil." + host:                                                           false,
		"demo-main.cluster-abcdef123456.ap-northeast-2.rds.amazonaws.com":        false,
		"demo-main.proxy-abcdef123456.ap-northeast-2.rds.amazonaws.com":          false,
		"demo-main.example.com":                                                  false,
		"demo.abcdef123456.ap-northeast-2.rds.amazonaws.com":                     false, // similar name
		"demo-assets-111122223333.abcdef123456.ap-northeast-2.rds.amazonaws.com": false,
	}
	for h, want := range cases {
		hit, m, _ := ix.dbByHost(strings.ToLower(h))
		if m != want {
			t.Errorf("%q: got %v want %v", h, m, want)
		}
		if m && !hit.review {
			t.Errorf("%q must be review", h)
		}
	}
}

func TestRejects(t *testing.T) {
	m := loadModel(t, fixture)
	f := write(t, "application.properties", strings.Join([]string{
		"spring.datasource.url=jdbc:postgresql://" + host + "/db?user=a&password=" + secretPW,
		"spring.r2dbc.url=r2dbc:postgresql://u:p@" + host + "/db",
		"database.host=${DB_HOST}",
		"s3.bucket=#{bucket}",
		"db.host=" + host,
		"database.host=other.example",
		"app.s3.bucket=demo-assets-111122223333",
		"spring.datasource.password=" + secretPW,
		"random.key=demo-assets-111122223333",
	}, "\n"))
	r := run(t, m, "service.api", f)
	// database.host is given two different values: rejected as a conflict.
	if r.Rejected[RejectCredential] != 2 || r.Rejected[RejectPlaceholder] != 1 || r.Rejected[RejectConflict] != 1 {
		t.Fatalf("%+v", r)
	}
	if r.Definite != 1 || r.Review != 1 {
		t.Fatalf("%+v", r)
	}
	if r.ValuesRead != 6 {
		t.Errorf("only allowlisted keys count: %+v", r)
	}
}

func TestAmbiguousTarget(t *testing.T) {
	src := fixture + `
database "dup" {
  vpc = vpc.v
  id    = "arn:aws-us-gov:rds:ap-northeast-2:111122223333:db:demo-main"
  title = "dup"
}
`
	m := loadModel(t, src)
	f := write(t, "a.yaml", "db:\n  host: "+host+"\n")
	r := run(t, m, "service.api", f)
	if len(r.Findings) != 0 || r.Rejected[RejectAmbiguous] != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestAlreadyLinkedSkipsSameKindOnly(t *testing.T) {
	src := fixture + `
connection "have" {
  from = service.api
  to   = database.main
  kind = "sql"
}
connection "sg" {
  from = service.api
  to   = bucket.assets
  kind = "network_allow"
}
`
	m := loadModel(t, src)
	f := write(t, "a.yaml", "db:\n  arn: "+arnMain+"\ns3:\n  bucket: demo-assets-111122223333\n")
	r := run(t, m, "service.api", f)
	if r.AlreadyLinked != 1 || len(r.Findings) != 1 || r.Findings[0].Kind != "s3" {
		t.Fatalf("%+v", r)
	}
}

func TestFileSkips(t *testing.T) {
	m := loadModel(t, fixture)
	dir := t.TempDir()
	good := filepath.Join(dir, "real.yml")
	_ = os.WriteFile(good, []byte("db:\n  arn: "+arnMain+"\n"), 0o600)
	link := filepath.Join(dir, "link.yml")
	if err := os.Symlink(good, link); err != nil {
		t.Skip(err)
	}
	big := filepath.Join(dir, "big.yml")
	_ = os.WriteFile(big, bytes.Repeat([]byte("# x\n"), maxFileBytes), 0o600)
	env := filepath.Join(dir, ".env")
	_ = os.WriteFile(env, []byte("DB="+arnMain), 0o600)
	envj := filepath.Join(dir, ".env.json")
	_ = os.WriteFile(envj, []byte(`{"db":{"arn":"`+arnMain+`"}}`), 0o600)
	txt := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(txt, []byte("x"), 0o600)
	bad := filepath.Join(dir, "bad.yaml")
	_ = os.WriteFile(bad, []byte("a: [unclosed"), 0o600)
	var specs []Spec
	for _, p := range []string{link, big, env, envj, txt, dir, bad, filepath.Join(dir, "missing.yml")} {
		specs = append(specs, Spec{"service.api", p})
	}
	r, err := Run(m, specs)
	if err != nil {
		t.Fatal(err)
	}
	if r.FilesRead != 0 || len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
	want := map[SkipReason]int{SkipSymlink: 1, SkipTooLarge: 1, SkipEnv: 2, SkipExtension: 2, SkipParse: 1, SkipUnreadable: 1}
	for k, n := range want {
		if r.FilesSkipped[k] != n {
			t.Errorf("%s: got %d want %d (%+v)", k, r.FilesSkipped[k], n, r.FilesSkipped)
		}
	}
	// A real file works.
	if r := run(t, m, "service.api", good); len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestNoWritesNoDirectorySearch(t *testing.T) {
	m := loadModel(t, fixture)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "application.yml"), []byte("db:\n  arn: "+arnMain+"\n"), 0o600)
	before, _ := os.ReadDir(dir)
	r := run(t, m, "service.api", dir) // a directory is not searched
	after, _ := os.ReadDir(dir)
	if len(before) != len(after) || len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestYAMLAliasAndMultiDoc(t *testing.T) {
	m := loadModel(t, fixture)
	f := write(t, "a.yaml", "x: &a "+arnMain+"\ndb:\n  arn: *a\n---\ns3:\n  bucket: demo-assets-111122223333\n")
	r := run(t, m, "service.api", f)
	if r.ValuesRead != 1 || len(r.Findings) != 1 {
		t.Fatalf("aliases are not followed: %+v", r)
	}
}

func TestHCLOutputValidAndEscaped(t *testing.T) {
	src := fixture + `
database "q" {
  vpc = vpc.v
  id    = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-q"
  title = "q"
}
`
	m := loadModel(t, src)
	f := write(t, "a.yaml", "db:\n  arn: "+arnMain+"\n  host: demo-q.abcdef123456.ap-northeast-2.rds.amazonaws.com\ns3:\n  bucket: demo-assets-111122223333\n")
	r := run(t, m, "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api", f)
	var buf bytes.Buffer
	if err := WriteHCL(&buf, r); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if _, d := hclparse.NewParser().ParseHCL(buf.Bytes(), "out.iw"); d.HasErrors() {
		t.Fatalf("invalid HCL: %v\n%s", d, out)
	}
	for _, want := range []string{"from = service.api", "to   = database.main", `via  = "manual"`, noteDefinite, "# connection", "# " + `  note = "` + noteReview} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	// Re-load as a hand-written map: it must validate and add exactly the
	// uncommented connections.
	m2 := loadModel(t, src+"\n"+out)
	if len(m2.Edges) != 2 {
		t.Errorf("edges: %d", len(m2.Edges))
	}
	if got := hclString(`a"${x}\n`); strings.Contains(got, "${x}") && !strings.Contains(got, "$${x}") {
		t.Errorf("unescaped interpolation: %s", got)
	}
	// Observed IDs are quoted strings.
	if got := hclRef(Ref{Key: `database["arn:x"]`, ID: "arn:x"}); got != `"arn:x"` {
		t.Errorf("got %s", got)
	}
}

func TestJSONShapeAndDeterminism(t *testing.T) {
	m := loadModel(t, fixture)
	f := write(t, "a.yaml", "db:\n  arn: "+arnMain+"\ns3:\n  bucket: demo-assets-111122223333\n")
	a, b := run(t, m, "service.api", f), run(t, m, "service.api", f)
	var x, y bytes.Buffer
	_ = WriteJSON(&x, a)
	_ = WriteJSON(&y, b)
	if x.String() != y.String() {
		t.Error("not stable")
	}
	var back map[string]any
	if err := json.Unmarshal(x.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(m, nil); err == nil {
		t.Error("no specs must fail")
	}
	if _, err := ParseSpec("noequals"); err == nil {
		t.Error("bad spec")
	}
	if _, err := ParseSpec("a=./b.yml"); err != nil {
		t.Error(err)
	}
}

const (
	clusterARN  = "arn:aws:rds:ap-northeast-2:111122223333:cluster:demo-aurora"
	clusterHost = "demo-aurora.cluster-abcdef123456.ap-northeast-2.rds.amazonaws.com"
	clusterRO   = "demo-aurora.cluster-ro-abcdef123456.ap-northeast-2.rds.amazonaws.com"
)

const clusterFixture = fixture + `
database "aurora" {
  vpc = vpc.v
  id    = "` + clusterARN + `"
  title = "demo-aurora"
}
`

func TestRDSClusterARNAndEndpoints(t *testing.T) {
	m := loadModel(t, clusterFixture)
	r := run(t, m, "service.api", write(t, "a.yaml", "db:\n  arn: "+clusterARN+"\n"))
	if r.Definite != 1 || r.Findings[0].Target.Key != "database.aurora" || r.Findings[0].Class != ClassRDSARN {
		t.Fatalf("%+v", r)
	}
	for _, h := range []string{clusterHost, clusterRO} {
		r = run(t, m, "service.api", write(t, "a.yaml", "db:\n  host: "+h+"\n"))
		if r.Review != 1 || r.Definite != 0 || r.Findings[0].Target.Key != "database.aurora" {
			t.Fatalf("%s: %+v", h, r)
		}
	}
}

func TestRDSClusterNoCrossType(t *testing.T) {
	// A DB instance and a cluster with the same name stay apart.
	src := fixture + `
database "inst" {
  vpc = vpc.v
  id    = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-aurora"
  title = "inst"
}
database "aurora" {
  vpc = vpc.v
  id    = "` + clusterARN + `"
  title = "aurora"
}
`
	m := loadModel(t, src)
	for h, want := range map[string]string{
		clusterHost: "database.aurora",
		"demo-aurora.abcdef123456.ap-northeast-2.rds.amazonaws.com": "database.inst",
	} {
		r := run(t, m, "service.api", write(t, "a.yaml", "db:\n  host: "+h+"\n"))
		if len(r.Findings) != 1 || r.Findings[0].Target.Key != want || r.Findings[0].Status != StatusReview {
			t.Errorf("%s: %+v", h, r)
		}
	}
	// Instance only on the map: a cluster endpoint must not match it.
	r := run(t, loadModel(t, fixture), "service.api", write(t, "a.yaml", "db:\n  host: demo-main.cluster-abcdef123456.ap-northeast-2.rds.amazonaws.com\n"))
	if len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
	// Wrong region, wrong name, other partition, bad hash.
	m = loadModel(t, clusterFixture+`
database "gov" {
  vpc = vpc.v
  id    = "arn:aws-us-gov:rds:us-gov-west-1:111122223333:cluster:demo-gov"
  title = "gov"
}
`)
	for _, h := range []string{
		"demo-aurora.cluster-abcdef123456.us-east-1.rds.amazonaws.com",
		"demo-auror.cluster-abcdef123456.ap-northeast-2.rds.amazonaws.com",
		"demo-gov.cluster-abcdef123456.us-gov-west-1.rds.amazonaws.com",
		"demo-aurora.cluster-ro-x.ap-northeast-2.rds.amazonaws.com",
		"demo-aurora.cluster-custom-abcdef123456.ap-northeast-2.rds.amazonaws.com",
	} {
		if r := run(t, m, "service.api", write(t, "a.yaml", "db:\n  host: "+h+"\n")); len(r.Findings) != 0 {
			t.Errorf("%s must not match: %+v", h, r)
		}
	}
	// A cluster ARN never matches a different resource type's ARN.
	r = run(t, m, "service.api", write(t, "a.yaml", "db:\n  arn: arn:aws:rds:ap-northeast-2:111122223333:db:demo-aurora\n"))
	if len(r.Findings) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestRDSClusterAmbiguous(t *testing.T) {
	m := loadModel(t, clusterFixture+`
database "dup" {
  vpc = vpc.v
  id    = "arn:aws:rds:ap-northeast-2:444455556666:cluster:demo-aurora"
  title = "dup"
}
`)
	r := run(t, m, "service.api", write(t, "a.yaml", "db:\n  host: "+clusterHost+"\n"))
	if len(r.Findings) != 0 || r.Rejected[RejectAmbiguous] != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestPostgresMySQLURLs(t *testing.T) {
	m := loadModel(t, fixture)
	for _, u := range []string{"postgres://" + host + ":5432/db", "postgresql://" + host + "/db", "mysql://" + host + "/db", "POSTGRES://" + host} {
		r := run(t, m, "service.api", write(t, "a.properties", "db.url="+u+"\n"))
		if r.Review != 1 || r.Definite != 0 {
			t.Errorf("%s: %+v", u, r)
		}
	}
	for _, u := range []string{"postgres://u:p@" + host + "/db", "mysql://" + host + "/db?password=x", "http://" + host + "/db", "mongodb://" + host} {
		r := run(t, m, "service.api", write(t, "a.properties", "db.url="+u+"\n"))
		if len(r.Findings) != 0 {
			t.Errorf("%s must not match: %+v", u, r)
		}
		if strings.HasPrefix(u, "postgres://u") && r.Rejected[RejectCredential] != 1 {
			t.Errorf("credential URL must be rejected: %+v", r)
		}
	}
}

func TestMalformedJSONNotParsedAsYAML(t *testing.T) {
	m := loadModel(t, fixture)
	for _, body := range []string{"db:\n  host: " + host + "\n", `{"db": {"host": "` + host + `"},}`, `{"db": {"host": "` + host + `"}`} {
		r := run(t, m, "service.api", write(t, "a.json", body))
		if r.FilesSkipped[SkipParse] != 1 || r.FilesRead != 0 || len(r.Findings) != 0 {
			t.Errorf("%q: %+v", body, r)
		}
	}
	r := run(t, m, "service.api", write(t, "a.json", `{"db": {"host": "`+host+`"}}`))
	if r.FilesRead != 1 || r.Review != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestMultiProfileConflictRejected(t *testing.T) {
	m := loadModel(t, clusterFixture)
	body := "db:\n  host: " + host + "\n---\ndb:\n  host: " + clusterHost + "\n"
	r := run(t, m, "service.api", write(t, "a.yaml", body))
	if len(r.Findings) != 0 || r.Rejected[RejectConflict] != 1 {
		t.Fatalf("%+v", r)
	}
}
