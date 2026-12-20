package aws

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

var update = flag.Bool("update", false, "rewrite golden files")

// readOnlyPrefixes are the only operation names sync may call.
var readOnlyPrefixes = []string{"Describe", "List", "Get"}

// TestReadOnlyAPIs fails when an interface the collector uses gains an
// operation that is not Describe*, List* or Get*.
func TestReadOnlyAPIs(t *testing.T) {
	apis := []reflect.Type{
		reflect.TypeFor[EC2API](), reflect.TypeFor[ECSAPI](), reflect.TypeFor[ELBv2API](), reflect.TypeFor[RDSAPI](),
		reflect.TypeFor[ElastiCacheAPI](), reflect.TypeFor[S3API](), reflect.TypeFor[Route53API](), reflect.TypeFor[IAMAPI](),
		reflect.TypeFor[QueueAPI](), reflect.TypeFor[TableAPI](), reflect.TypeFor[STSAPI](), reflect.TypeFor[ResourceExplorerAPI](), reflect.TypeFor[TaggingAPI](),
		reflect.TypeFor[LambdaAPI](), reflect.TypeFor[APIGatewayAPI](), reflect.TypeFor[APIGatewayV2API](), reflect.TypeFor[CloudFrontAPI](),
		reflect.TypeFor[RDSClusterAPI](), reflect.TypeFor[ELBv2AttributesAPI](),
	}
	for _, api := range apis {
		for i := range api.NumMethod() {
			name := api.Method(i).Name
			ok := false
			for _, p := range readOnlyPrefixes {
				ok = ok || strings.HasPrefix(name, p)
			}
			if !ok {
				t.Errorf("%s.%s is not a read-only operation", api.Name(), name)
			}
		}
	}
	// Every field of the client sets must be one of the interfaces above, so
	// a raw SDK client cannot be smuggled in.
	allowed := map[reflect.Type]bool{}
	for _, a := range apis {
		allowed[a] = true
	}
	for _, set := range []reflect.Type{reflect.TypeFor[Clients](), reflect.TypeFor[RegionalClients]()} {
		for i := range set.NumField() {
			f := set.Field(i)
			switch f.Type.Kind() {
			case reflect.String, reflect.Slice:
				continue
			case reflect.Func:
				if f.Type.NumOut() != 1 || !allowed[f.Type.Out(0)] {
					t.Errorf("%s.%s returns %s, not a read-only interface", set.Name(), f.Name, f.Type)
				}
			default:
				if !allowed[f.Type] {
					t.Errorf("%s.%s has type %s, not a read-only interface", set.Name(), f.Name, f.Type)
				}
			}
		}
	}
}

func TestCollectGolden(t *testing.T) {
	res, err := Collect(context.Background(), fakeClients())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	for _, f := range res.Files {
		got := observed.Render(f)
		golden := filepath.Join("testdata", f.Name())
		if *update {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%v (run with -update)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from golden\n--- got ---\n%s", f.Name(), got)
		}
	}
}

func TestCollectInfersAndHidesSecrets(t *testing.T) {
	res, err := Collect(context.Background(), fakeClients())
	if err != nil {
		t.Fatal(err)
	}
	var all bytes.Buffer
	for _, f := range res.Files {
		all.Write(observed.Render(f))
	}
	text := all.String()
	for _, want := range []string{
		`connection "security_group/demo-api->demo-main"`,     // service -> RDS via SG reference
		`connection "security_group/demo-api->demo-sessions"`, // service -> cache
		`kind     = "network_allow"`,
		`connection "alb_rule/demo-alb->demo-api"`,
		`connection "dns/api.demo.example->demo-alb"`,
		`connection "nat_ip/` + fNAT + `->demo-main"`,
		`via      = "dns"`,
		`points_to = "` + fLB + `"`,
		`secrets         = ["demo/api/database-url", "/demo/api/pay-key"]`,
		`trusted_by = ["token.actions.githubusercontent.com"]`,
		`public_access_blocked = false`,
		`internet = false`,
		`nat      = "` + fNAT + `"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("observed files lack %s", want)
		}
	}
	for _, never := range []string{"plain-text-value-that-must-not-leak", "verification=kept-out", "AWSServiceRoleForSupport", "nat-0deleted", "team"} {
		if strings.Contains(text, never) {
			t.Errorf("observed files contain %q", never)
		}
	}
}

// TestCollectPartialAccess keeps going when one service is denied.
func TestCollectPartialAccess(t *testing.T) {
	c := fakeClients()
	c.Regions[0].RDS = deniedRDS{}
	res, err := Collect(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "AccessDenied") {
		t.Fatalf("want one AccessDenied warning, got %v", res.Warnings)
	}
}

// TestObservedValidates writes the collected files next to a hand-written
// file and checks the whole directory with validate.
func TestObservedValidates(t *testing.T) {
	res, err := Collect(context.Background(), fakeClients())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := observed.Write(filepath.Join(dir, "observed"), res.Files); err != nil {
		t.Fatal(err)
	}
	human := `service "api" {
  id = "` + fAPI + `"
  title  = "Store API"
}
note "n" {
  on   = service.api
  text = "named after sync"
}
`
	if err := os.WriteFile(filepath.Join(dir, "store.iw"), []byte(human), 0o644); err != nil {
		t.Fatal(err)
	}
	v := validate.Run(dir)
	if len(v.Diags) > 0 {
		var buf bytes.Buffer
		_ = validate.WriteText(&buf, v, 100, false)
		t.Fatalf("collected files do not validate cleanly:\n%s", buf.String())
	}
	if c := v.Model.Count(); c.Merged != 1 || c.Edges == 0 {
		t.Fatalf("unexpected counts %+v", c)
	}
}

func TestSecretName(t *testing.T) {
	for in, want := range map[string]string{
		"arn:aws:secretsmanager:ap-northeast-2:111122223333:secret:demo/db-AbCdEf":            "demo/db",
		"arn:aws:secretsmanager:ap-northeast-2:111122223333:secret:demo/db-AbCdEf:password::": "demo/db",
		"arn:aws:ssm:ap-northeast-2:111122223333:parameter/demo/key":                          "/demo/key",
		"demo-plain-name": "demo-plain-name",
	} {
		if got := SecretName(in); got != want {
			t.Errorf("SecretName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteRefusesSecretsAndRemovesStale(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, fAccount+".us-east-1.iw")
	other := filepath.Join(dir, "999999999999.us-east-1.iw")
	for _, p := range []string{stale, other} {
		if err := os.WriteFile(p, []byte(observed.Header+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ok := observed.File{Account: fAccount, Scope: observed.GlobalScope}
	if err := observed.Write(dir, []observed.File{ok}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale file of the same account was not removed")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("file of another account was removed")
	}

	bad := observed.File{Account: fAccount, Scope: observed.GlobalScope, Blocks: []observed.Block{{
		Kind: "external", Label: "x", Attrs: observed.Str(nil, "url", "https://b.example/k?X-Amz-Signature=abc"),
	}}}
	if err := observed.Write(dir, []observed.File{bad}); err == nil {
		t.Fatal("Write accepted a pre-signed URL")
	}
}

// iamActionPrefix maps each API interface to its IAM action prefix, and
// iamActionName renames the operations whose IAM action has another name.
var iamActionPrefix = map[reflect.Type]string{
	reflect.TypeFor[QueueAPI](): "sqs", reflect.TypeFor[TableAPI](): "dynamodb",
	reflect.TypeFor[EC2API]():              "ec2",
	reflect.TypeFor[ECSAPI]():              "ecs",
	reflect.TypeFor[ELBv2API]():            "elasticloadbalancing",
	reflect.TypeFor[RDSAPI]():              "rds",
	reflect.TypeFor[RDSClusterAPI]():       "rds",
	reflect.TypeFor[ELBv2AttributesAPI]():  "elasticloadbalancing",
	reflect.TypeFor[ElastiCacheAPI]():      "elasticache",
	reflect.TypeFor[S3API]():               "s3",
	reflect.TypeFor[Route53API]():          "route53",
	reflect.TypeFor[IAMAPI]():              "iam",
	reflect.TypeFor[ResourceExplorerAPI](): "resource-explorer-2",
	reflect.TypeFor[TaggingAPI]():          "tag",
	reflect.TypeFor[LambdaAPI]():           "lambda",
	reflect.TypeFor[CloudFrontAPI]():       "cloudfront",
	reflect.TypeFor[APIGatewayAPI]():       "apigateway",
	reflect.TypeFor[APIGatewayV2API]():     "apigateway",
}

var iamActionName = map[string]string{
	"s3:ListBuckets":          "s3:ListAllMyBuckets",
	"s3:GetPublicAccessBlock": "s3:GetBucketPublicAccessBlock",
	// API Gateway authorizes reads with one action per HTTP verb.
	"apigateway:GetRestApis":     "apigateway:GET",
	"apigateway:GetResources":    "apigateway:GET",
	"apigateway:GetApis":         "apigateway:GET",
	"apigateway:GetIntegrations": "apigateway:GET",
}

// TestPolicyMatchesCode keeps docs/aws/readonly-policy.json in step with the
// operations the collector can call (sts:GetCallerIdentity needs no permission).
func TestPolicyMatchesCode(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "aws", "readonly-policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy struct {
		Statement []struct{ Action []string }
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	inPolicy := map[string]bool{}
	for _, st := range policy.Statement {
		for _, a := range st.Action {
			inPolicy[a] = true
		}
	}
	inCode := map[string]bool{}
	for api, prefix := range iamActionPrefix {
		for i := range api.NumMethod() {
			action := prefix + ":" + api.Method(i).Name
			if renamed, ok := iamActionName[action]; ok {
				action = renamed
			}
			inCode[action] = true
			if !inPolicy[action] {
				t.Errorf("code calls %s but readonly-policy.json does not allow it", action)
			}
		}
	}
	for a := range inPolicy {
		if !inCode[a] {
			t.Errorf("readonly-policy.json allows %s, which the code never calls", a)
		}
	}
}
