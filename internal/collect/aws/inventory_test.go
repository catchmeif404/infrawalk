package aws

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	re2 "github.com/aws/aws-sdk-go-v2/service/resourceexplorer2"
	re2types "github.com/aws/aws-sdk-go-v2/service/resourceexplorer2/types"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	tagtypes "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi/types"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

const (
	fTable  = "arn:aws:dynamodb:ap-northeast-2:111122223333:table/demo-carts"
	fFunc   = "arn:aws:lambda:ap-northeast-2:111122223333:function:demo-thumbs"
	fQueue  = "arn:aws:sqs:ap-northeast-2:111122223333:demo-orders"
	fCDN    = "arn:aws:cloudfront::111122223333:distribution/E2DEMO0000000"
	fAPIGW  = "arn:aws:apigateway:ap-northeast-2::/restapis/a1b2c3d4e5"
	fOther  = "arn:aws:sns:us-east-1:111122223333:demo-elsewhere"
	fSnap   = "arn:aws:ec2:ap-northeast-2:111122223333:snapshot/snap-0123456789abcdef0"
	fVPCARN = "arn:aws:ec2:ap-northeast-2:111122223333:vpc/" + fVPC
)

type fakeExplorer struct{ noView bool }

func (f fakeExplorer) GetDefaultView(context.Context, *re2.GetDefaultViewInput, ...func(*re2.Options)) (*re2.GetDefaultViewOutput, error) {
	if f.noView {
		return &re2.GetDefaultViewOutput{}, nil
	}
	return &re2.GetDefaultViewOutput{ViewArn: aws.String("arn:aws:resource-explorer-2:ap-northeast-2:111122223333:view/default/0")}, nil
}

func (fakeExplorer) ListResources(_ context.Context, in *re2.ListResourcesInput, _ ...func(*re2.Options)) (*re2.ListResourcesOutput, error) {
	res := func(arn, typ, region string) re2types.Resource {
		return re2types.Resource{Arn: aws.String(arn), ResourceType: aws.String(typ), Region: aws.String(region)}
	}
	if in.NextToken == nil {
		return &re2.ListResourcesOutput{NextToken: aws.String("page2"), Resources: []re2types.Resource{
			res(fTable, "dynamodb:table", fRegion),
			res(fFunc+":7", "lambda:function", fRegion),
			res(fQueue, "sqs:queue", fRegion),
			res(fVPCARN, "ec2:vpc", fRegion),
			res(fSnap, "ec2:snapshot", fRegion),
		}}, nil
	}
	return &re2.ListResourcesOutput{Resources: []re2types.Resource{
		res(fCDN, "cloudfront:distribution", "global"),
		res(fAPIGW, "apigateway:restapis", fRegion),
		res(fOther, "sns:topic", "us-east-1"),
		res(fCluster, "ecs:cluster", fRegion),
	}}, nil
}

type fakeTagging struct{}

func (fakeTagging) GetResources(context.Context, *tagging.GetResourcesInput, ...func(*tagging.Options)) (*tagging.GetResourcesOutput, error) {
	return &tagging.GetResourcesOutput{PaginationToken: aws.String(""), ResourceTagMappingList: []tagtypes.ResourceTagMapping{
		{ResourceARN: aws.String(fTable), Tags: []tagtypes.Tag{{Key: aws.String("Name"), Value: aws.String("Carts")}}},
		{ResourceARN: aws.String(fQueue)},
	}}, nil
}

func inventoryClients(ex ResourceExplorerAPI) Clients {
	c := fakeClients()
	c.Regions[0].Explorer = ex
	c.Regions[0].Tagging = fakeTagging{}
	return c
}

func blocksByLabel(res Result) map[string]observed.Block {
	out := map[string]observed.Block{}
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			out[b.Label] = b
		}
	}
	return out
}

func attr(b observed.Block, name string) string {
	for _, a := range b.Attrs {
		if a.Name == name {
			return a.Value.AsString()
		}
	}
	return ""
}

func TestInventoryWithResourceExplorer(t *testing.T) {
	res, err := Collect(context.Background(), inventoryClients(fakeExplorer{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	got := blocksByLabel(res)
	want := map[string]lang.Kind{fTable: lang.KindDatabase, fFunc: lang.KindFunction, fQueue: lang.KindQueue, fCDN: lang.KindResource, fAPIGW: lang.KindResource}
	for arn, kind := range want {
		if got[arn].Kind != kind {
			t.Errorf("%s: kind %q, want %q", arn, got[arn].Kind, kind)
		}
	}
	if typ := attr(got[fCDN], "type"); typ != "cloudfront:distribution" {
		t.Errorf("cloudfront type %q", typ)
	}
	// Read in depth already, noise, versions and regions this source does not sync are left out.
	for _, arn := range []string{fVPCARN, fSnap, fOther, fFunc + ":7"} {
		if _, ok := got[arn]; ok {
			t.Errorf("%s should not be listed", arn)
		}
	}
	if got[fCluster].Kind != lang.KindCluster {
		t.Errorf("the ECS cluster read in depth must stay a cluster, got %q", got[fCluster].Kind)
	}
}

func TestInventoryFallsBackToTags(t *testing.T) {
	res, err := Collect(context.Background(), inventoryClients(fakeExplorer{noView: true}))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Resource Explorer") {
		t.Fatalf("want one Resource Explorer warning, got %v", res.Warnings)
	}
	got := blocksByLabel(res)
	if got[fTable].Kind != lang.KindDatabase || attr(got[fTable], lang.AttrTitle) != "Carts" {
		t.Errorf("tagged table: %+v", got[fTable])
	}
	if got[fQueue].Kind != lang.KindQueue || attr(got[fQueue], lang.AttrTitle) != "demo-orders" {
		t.Errorf("tagged queue: %+v", got[fQueue])
	}
	if _, ok := got[fCDN]; ok {
		t.Errorf("untagged resources cannot be listed without Resource Explorer")
	}
}

// A person (or an AI through MCP) places a listed resource by naming it with
// id and setting a parent; that parent wins over the synced account.
func TestInventoryPlacedByHand(t *testing.T) {
	res, err := Collect(context.Background(), inventoryClients(fakeExplorer{}))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := observed.Write(filepath.Join(dir, "observed"), res.Files); err != nil {
		t.Fatal(err)
	}
	human := `function "thumbs" {
  id  = "` + fFunc + `"
  vpc = "` + fVPC + `"
}
connection "thumbs_to_carts" {
  from = function.thumbs
  to   = "` + fTable + `"
  kind = "kv"
}
`
	if err := os.WriteFile(filepath.Join(dir, "placed.iw.hcl"), []byte(human), 0o644); err != nil {
		t.Fatal(err)
	}
	v := validate.Run(dir)
	if len(v.Diags) > 0 {
		var buf bytes.Buffer
		_ = validate.WriteText(&buf, v, 100, false)
		t.Fatalf("does not validate:\n%s", buf.String())
	}
	kinds := map[string]lang.Kind{}
	for _, n := range v.Model.Nodes {
		kinds[string(n.Key)] = n.Kind
	}
	for _, n := range v.Model.Nodes {
		if n.ID == fFunc {
			if kinds[string(n.Parent)] != lang.KindVPC {
				t.Fatalf("function parent %q, want the VPC", n.Parent)
			}
			return
		}
	}
	t.Fatal("function not found")
}
