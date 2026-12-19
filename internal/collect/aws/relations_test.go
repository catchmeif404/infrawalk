package aws

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	agtypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	ag2types "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	ectypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

const (
	fDBHost   = "demo-main.c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com"
	fHTTPAPI  = "arn:aws:apigateway:ap-northeast-2::/apis/h1t2t3p4a5"
	fSecret   = "plain-secret-value-must-not-leak"
	fBucket   = "arn:aws:s3:::demo-assets-111122223333"
	fCDNHost  = "d111111abcdef8.cloudfront.net"
	fStreamFn = "arn:aws:lambda:ap-northeast-2:111122223333:function:demo-carts-audit"
)

type fakeLambda struct{}

func (fakeLambda) GetFunctionConfiguration(context.Context, *lambda.GetFunctionConfigurationInput, ...func(*lambda.Options)) (*lambda.GetFunctionConfigurationOutput, error) {
	return &lambda.GetFunctionConfigurationOutput{}, nil
}

func (fakeLambda) ListFunctions(context.Context, *lambda.ListFunctionsInput, ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error) {
	return &lambda.ListFunctionsOutput{Functions: []lambdatypes.FunctionConfiguration{
		{FunctionArn: aws.String(fFunc), FunctionName: aws.String("demo-thumbs"), Runtime: lambdatypes.RuntimeNodejs22x,
			Role:      aws.String("arn:aws:iam::111122223333:role/demo-thumbs"),
			VpcConfig: &lambdatypes.VpcConfigResponse{VpcId: aws.String(fVPC), SubnetIds: []string{fPrivate}, SecurityGroupIds: []string{fSGApp}},
			Environment: &lambdatypes.EnvironmentResponse{Variables: map[string]string{
				"ORDERS_QUEUE_URL": "https://sqs.ap-northeast-2.amazonaws.com/111122223333/demo-orders",
				"DATABASE_HOST":    fDBHost + ":5432",
				"IMAGES_BUCKET":    "demo-assets-111122223333",
				"API_TOKEN":        fSecret,
				"STAGE":            "prod",
				"SESSION_HOST":     fSLHost + ":6379",
			}}},
		{FunctionArn: aws.String(fStreamFn), FunctionName: aws.String("demo-carts-audit"), Runtime: lambdatypes.RuntimePython313},
	}}, nil
}

func (fakeLambda) ListEventSourceMappings(context.Context, *lambda.ListEventSourceMappingsInput, ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error) {
	return &lambda.ListEventSourceMappingsOutput{EventSourceMappings: []lambdatypes.EventSourceMappingConfiguration{
		{EventSourceArn: aws.String(fQueue), FunctionArn: aws.String(fFunc), State: aws.String("Enabled")},
		{EventSourceArn: aws.String(fTable + "/stream/2026-12-16T00:00:00.000"), FunctionArn: aws.String(fStreamFn + ":live")},
	}}, nil
}

type fakeREST struct{}

func (fakeREST) GetRestApis(context.Context, *apigateway.GetRestApisInput, ...func(*apigateway.Options)) (*apigateway.GetRestApisOutput, error) {
	return &apigateway.GetRestApisOutput{Items: []agtypes.RestApi{{Id: aws.String("a1b2c3d4e5"), Name: aws.String("demo-store")}}}, nil
}

func (fakeREST) GetResources(context.Context, *apigateway.GetResourcesInput, ...func(*apigateway.Options)) (*apigateway.GetResourcesOutput, error) {
	uri := "arn:aws:apigateway:ap-northeast-2:lambda:path/2015-03-31/functions/" + fFunc + "/invocations"
	return &apigateway.GetResourcesOutput{Items: []agtypes.Resource{
		{Path: aws.String("/thumbs/{key}"), ResourceMethods: map[string]agtypes.Method{"GET": {MethodIntegration: &agtypes.Integration{Uri: aws.String(uri)}}}},
		{Path: aws.String("/health"), ResourceMethods: map[string]agtypes.Method{"GET": {MethodIntegration: &agtypes.Integration{Type: agtypes.IntegrationTypeMock}}}},
	}}, nil
}

type fakeHTTP struct{}

func (fakeHTTP) GetApis(context.Context, *apigatewayv2.GetApisInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApisOutput, error) {
	return &apigatewayv2.GetApisOutput{Items: []ag2types.Api{{ApiId: aws.String("h1t2t3p4a5"), Name: aws.String("demo-partner"),
		ApiEndpoint: aws.String("https://h1t2t3p4a5.execute-api.ap-northeast-2.amazonaws.com")}}}, nil
}

func (fakeHTTP) GetIntegrations(context.Context, *apigatewayv2.GetIntegrationsInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetIntegrationsOutput, error) {
	return &apigatewayv2.GetIntegrationsOutput{Items: []ag2types.Integration{{IntegrationUri: aws.String(fListener), IntegrationType: ag2types.IntegrationTypeHttpProxy}}}, nil
}

type fakeCDN struct{}

func (fakeCDN) ListDistributions(context.Context, *cloudfront.ListDistributionsInput, ...func(*cloudfront.Options)) (*cloudfront.ListDistributionsOutput, error) {
	return &cloudfront.ListDistributionsOutput{DistributionList: &cftypes.DistributionList{Items: []cftypes.DistributionSummary{{
		ARN: aws.String(fCDN), Id: aws.String("E2DEMO0000000"), DomainName: aws.String(fCDNHost), Status: aws.String("Deployed"),
		Aliases: &cftypes.Aliases{Items: []string{"shop.demo.example"}},
		Origins: &cftypes.Origins{Items: []cftypes.Origin{
			{Id: aws.String("web"), DomainName: aws.String(fLBDNS)},
			{Id: aws.String("images"), DomainName: aws.String("demo-assets-111122223333.s3.ap-northeast-2.amazonaws.com")},
			{Id: aws.String("partner"), DomainName: aws.String("h1t2t3p4a5.execute-api.ap-northeast-2.amazonaws.com")},
			{Id: aws.String("elsewhere"), DomainName: aws.String("origin.partner.example")},
		}},
	}}}}, nil
}

type fakeRDSWithEndpoint struct{ fakeRDS }

func (f fakeRDSWithEndpoint) DescribeDBInstances(ctx context.Context, in *rds.DescribeDBInstancesInput, o ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error) {
	out, err := f.fakeRDS.DescribeDBInstances(ctx, in, o...)
	out.DBInstances[0].Endpoint = &rdstypes.Endpoint{Address: aws.String(fDBHost), Port: aws.Int32(5432)}
	return out, err
}

const (
	fInstance   = "arn:aws:ec2:ap-northeast-2:111122223333:instance/i-0a1b2c3d4e5f60718"
	fServerless = "arn:aws:elasticache:ap-northeast-2:111122223333:serverlesscache:demo-sessions-sl"
	fSLHost     = "demo-sessions-sl-abc123.serverless.apn2.cache.amazonaws.com"
)

// fakeEC2Instances adds one running and one terminated instance.
type fakeEC2Instances struct{ fakeEC2 }

func (fakeEC2Instances) DescribeInstances(context.Context, *ec2.DescribeInstancesInput, ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	return &ec2.DescribeInstancesOutput{Reservations: []ec2types.Reservation{{Instances: []ec2types.Instance{
		{InstanceId: aws.String("i-0a1b2c3d4e5f60718"), VpcId: aws.String(fVPC), SubnetId: aws.String(fPrivate), InstanceType: ec2types.InstanceTypeT3Small,
			State: &ec2types.InstanceState{Name: ec2types.InstanceStateNameRunning}, PrivateIpAddress: aws.String("10.20.10.15"),
			SecurityGroups: []ec2types.GroupIdentifier{{GroupId: aws.String(fSGData)}},
			Tags:           []ec2types.Tag{{Key: aws.String("Name"), Value: aws.String("demo-bastion")}}},
		{InstanceId: aws.String("i-0dead000000000000"), State: &ec2types.InstanceState{Name: ec2types.InstanceStateNameTerminated}},
	}}}}, nil
}

type fakeServerless struct{ fakeCache }

func (fakeServerless) DescribeServerlessCaches(context.Context, *elasticache.DescribeServerlessCachesInput, ...func(*elasticache.Options)) (*elasticache.DescribeServerlessCachesOutput, error) {
	return &elasticache.DescribeServerlessCachesOutput{ServerlessCaches: []ectypes.ServerlessCache{{
		ARN: aws.String(fServerless), ServerlessCacheName: aws.String("demo-sessions-sl"), Engine: aws.String("valkey"), MajorEngineVersion: aws.String("8"),
		SubnetIds: []string{fPrivate}, SecurityGroupIds: []string{fSGData},
		Endpoint: &ectypes.Endpoint{Address: aws.String(fSLHost), Port: aws.Int32(6379)},
	}}}, nil
}

func relationClients() Clients {
	c := inventoryClients(fakeExplorer{})
	c.CloudFront = fakeCDN{}
	r := &c.Regions[0]
	r.Lambda, r.APIGateway, r.APIGatewayV2, r.RDS = fakeLambda{}, fakeREST{}, fakeHTTP{}, fakeRDSWithEndpoint{}
	r.EC2, r.ElastiCache = fakeEC2Instances{}, fakeServerless{}
	return c
}

func TestInstancesAndServerlessCaches(t *testing.T) {
	res, err := Collect(context.Background(), relationClients())
	if err != nil {
		t.Fatal(err)
	}
	blocks := blocksByLabel(res)
	in := blocks[fInstance]
	if in.Kind != lang.KindInstance || attr(in, lang.AttrVPC) != fVPC || attr(in, lang.AttrTitle) != "demo-bastion" || attr(in, "status") != "running" {
		t.Errorf("instance: %+v", in)
	}
	for label := range blocks {
		if strings.Contains(label, "i-0dead") {
			t.Errorf("terminated instance listed: %s", label)
		}
	}
	sl := blocks[fServerless]
	if sl.Kind != lang.KindCache || attr(sl, lang.AttrVPC) != fVPC {
		t.Errorf("serverless cache: %+v", sl)
	}
	got := connectionsOf(res)
	// The app security group reaches the data group both use: inferred links.
	if !strings.HasPrefix(got[fAPI+" -> "+fInstance], "security_group") || !strings.HasPrefix(got[fAPI+" -> "+fServerless], "security_group") {
		t.Errorf("security group links missing: %v", got)
	}
}

// connectionsOf lists from -> to: via (evidence) for every connection.
func connectionsOf(res Result) map[string]string {
	out := map[string]string{}
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			if b.Kind == lang.KindConnection {
				out[attr(b, lang.AttrFrom)+" -> "+attr(b, lang.AttrTo)] = attr(b, lang.AttrVia) + " (" + attr(b, "evidence") + ")"
			}
		}
	}
	return out
}

func TestRelationsFromConfiguration(t *testing.T) {
	res, err := Collect(context.Background(), relationClients())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	got := connectionsOf(res)
	want := map[string]string{
		fFunc + " -> " + fQueue:     "env (variable ORDERS_QUEUE_URL (Lambda demo-thumbs))",
		fFunc + " -> " + fBucket:    "env (variable IMAGES_BUCKET (Lambda demo-thumbs))",
		fQueue + " -> " + fFunc:     "trigger (event source mapping (enabled))",
		fTable + " -> " + fStreamFn: "trigger (event source mapping)",
		fAPIGW + " -> " + fFunc:     "integration (GET /thumbs/{key})",
		fHTTPAPI + " -> " + fLB:     "integration (integration http_proxy)",
		fCDN + " -> " + fLB:         "origin (origin web)",
		fCDN + " -> " + fBucket:     "origin (origin images)",
		fCDN + " -> " + fHTTPAPI:    "origin (origin partner)",
	}
	for pair, w := range want {
		if got[pair] != w {
			t.Errorf("%s\n  got  %q\n  want %q", pair, got[pair], w)
		}
	}
	// The endpoint establishes the dependency. The shared group corroborates it.
	db := got[fFunc+" -> "+fDB]
	if !strings.HasPrefix(db, "env (") || !strings.Contains(db, "allows") || !strings.Contains(db, "variable DATABASE_HOST (Lambda demo-thumbs)") {
		t.Errorf("database connection should be one, with both kinds of evidence: %q", db)
	}
	if sl := got[fFunc+" -> "+fServerless]; !strings.Contains(sl, "variable SESSION_HOST (Lambda demo-thumbs)") {
		t.Errorf("serverless cache endpoint in env not matched: %q", sl)
	}
	blocks := blocksByLabel(res)
	if fn := blocks[fFunc]; fn.Kind != lang.KindFunction || attr(fn, lang.AttrVPC) != fVPC {
		t.Errorf("Lambda not placed in its VPC: %+v", fn)
	}
	if cdn := blocks[fCDN]; attr(cdn, lang.AttrTitle) != "shop.demo.example" || attr(cdn, "type") != typeCDN {
		t.Errorf("distribution: %+v", cdn)
	}
	// Values stay out of every file; a value matching nothing links nothing.
	for _, f := range res.Files {
		if s := string(observed.Render(f)); strings.Contains(s, fSecret) || strings.Contains(s, "demo-orders\"\n  value") || strings.Contains(s, ":5432") {
			t.Fatalf("an environment value reached %s:\n%s", f.Name(), s)
		}
	}
	for pair := range got {
		if strings.Contains(pair, "partner.example") {
			t.Errorf("unknown origin was linked: %s", pair)
		}
	}
}

func TestResolveValues(t *testing.T) {
	c := &collector{partition: "aws", kindOf: map[string]lang.Kind{fLB: lang.KindLoadBalancer, fTable: lang.KindDatabase, fFunc: lang.KindFunction, fBucket: lang.KindBucket},
		hosts: map[string]string{fLBDNS: fLB}, names: map[string]string{"demo-assets-111122223333": fBucket}}
	cases := map[string]string{
		fListener:                                   fLB,
		fTable + "/stream/2026":                     fTable,
		fFunc + ":7":                                fFunc,
		"https://" + fLBDNS + "/v1/orders":          fLB,
		"dualstack." + fLBDNS:                       fLB,
		"demo-assets-111122223333.s3.amazonaws.com": fBucket,
		"s3://demo-assets-111122223333/":            fBucket,
		"arn:aws:apigateway:x:lambda:path/functions/" + fFunc + "/i": fFunc,
		"prod": "",
		"":     "",
	}
	for in, want := range cases {
		if got, _ := c.resolve(in); got != want {
			t.Errorf("resolve(%q) = %q, want %q", in, got, want)
		}
	}
}
