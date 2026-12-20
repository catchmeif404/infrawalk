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
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	re2 "github.com/aws/aws-sdk-go-v2/service/resourceexplorer2"
	re2types "github.com/aws/aws-sdk-go-v2/service/resourceexplorer2/types"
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

const (
	fCluster2   = "arn:aws:rds:ap-northeast-2:111122223333:cluster:demo-aurora"
	fWriterHost = "demo-aurora.cluster-c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com"
	fReaderHost = "demo-aurora.cluster-ro-c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com"
	fManaged    = "arn:aws:secretsmanager:ap-northeast-2:111122223333:secret:rds!cluster-0a1b2c3d-AbCdEf"
	fLogBucket  = "arn:aws:s3:::demo-logs-111122223333"
	fDBPassword = "pw-must-not-leak-9f8e7d"
)

// fakeAurora adds the optional cluster API to the fake RDS, in two pages.
type fakeAurora struct {
	fakeRDSWithEndpoint
	denied bool
}

func (f fakeAurora) DescribeDBClusters(_ context.Context, in *rds.DescribeDBClustersInput, _ ...func(*rds.Options)) (*rds.DescribeDBClustersOutput, error) {
	if f.denied {
		return nil, fakeAPIError{code: "AccessDenied"}
	}
	cl := rdstypes.DBCluster{DBClusterArn: aws.String(fCluster2), DBClusterIdentifier: aws.String("demo-aurora"), Engine: aws.String("aurora-postgresql"),
		Endpoint: aws.String(fWriterHost), ReaderEndpoint: aws.String(fReaderHost),
		MasterUserSecret: &rdstypes.MasterUserSecret{SecretArn: aws.String(fManaged)}}
	if in.Marker == nil {
		return &rds.DescribeDBClustersOutput{Marker: aws.String("page2"), DBClusters: []rdstypes.DBCluster{cl}}, nil
	}
	return &rds.DescribeDBClustersOutput{DBClusters: []rdstypes.DBCluster{cl}}, nil // repeated: must not duplicate
}

// fakeELBLogs adds the optional attributes API to the fake load balancer.
type fakeELBLogs struct {
	fakeELB
	bucket, enabled string
	denied          bool
}

func (f fakeELBLogs) DescribeLoadBalancerAttributes(context.Context, *elbv2.DescribeLoadBalancerAttributesInput, ...func(*elbv2.Options)) (*elbv2.DescribeLoadBalancerAttributesOutput, error) {
	if f.denied {
		return nil, fakeAPIError{code: "AccessDenied"}
	}
	return &elbv2.DescribeLoadBalancerAttributesOutput{Attributes: []elbtypes.LoadBalancerAttribute{
		{Key: aws.String("idle_timeout.timeout_seconds"), Value: aws.String("60")},
		{Key: aws.String("access_logs.s3.enabled"), Value: aws.String(f.enabled)},
		{Key: aws.String("access_logs.s3.bucket"), Value: aws.String(f.bucket)},
	}}, nil
}

type clusterExplorer struct{ fakeExplorer }

func (clusterExplorer) ListResources(_ context.Context, _ *re2.ListResourcesInput, _ ...func(*re2.Options)) (*re2.ListResourcesOutput, error) {
	return &re2.ListResourcesOutput{Resources: []re2types.Resource{
		{Arn: aws.String(fCluster2), ResourceType: aws.String("rds:cluster"), Region: aws.String(fRegion)},
	}}, nil
}

// lambdaEnv serves one function with the given environment.
type lambdaEnv struct {
	fakeLambda
	env map[string]string
}

func (l lambdaEnv) ListFunctions(context.Context, *lambda.ListFunctionsInput, ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error) {
	return &lambda.ListFunctionsOutput{Functions: []lambdatypes.FunctionConfiguration{
		{FunctionArn: aws.String(fFunc), FunctionName: aws.String("demo-thumbs"), Runtime: lambdatypes.RuntimeNodejs22x,
			Environment: &lambdatypes.EnvironmentResponse{Variables: l.env}},
	}}, nil
}

func envClients(env map[string]string) Clients {
	c := inventoryClients(clusterExplorer{})
	r := &c.Regions[0]
	r.Lambda, r.RDS = lambdaEnv{env: env}, fakeAurora{}
	r.ELBv2 = fakeELBLogs{enabled: "true", bucket: "demo-logs-111122223333"}
	return c
}

func renderAll(res Result) string {
	var sb strings.Builder
	for _, f := range res.Files {
		sb.Write(observed.Render(f))
	}
	return sb.String()
}

func TestStructuredDatabaseEndpoints(t *testing.T) {
	spoof := "demo-main.c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com.evil.example"
	res, err := Collect(context.Background(), envClients(map[string]string{
		"JDBC_URL":    "jdbc:postgresql://" + fWriterHost + ":5432," + fReaderHost + ":5432/app?user=app&password=" + fDBPassword,
		"R2DBC_URL":   "r2dbc:pool:postgresql://app:" + fDBPassword + "@" + fDBHost + ":5432/app",
		"ADO":         "Server=" + fWriterHost + ";Port=5432;Database=app;User Id=app;Password=" + fDBPassword,
		"SPOOF_URL":   "jdbc:mysql://" + spoof + ":3306/app",
		"QUERY_ONLY":  "jdbc:postgresql://db.internal.example:5432/app?host=" + fDBHost,
		"CRED_ONLY":   "postgres://" + fDBHost + ":" + fDBPassword + "@db.internal.example/app",
		"ADO_PWD":     "Server=db.internal.example;Password=x host=" + fDBHost,
		"CACHE_JSON":  `{"host":"` + fSLHost + `"}`,
		"UNRELATED_X": "demo-aurora",
		"JSON_CRED":   `{"user":"app","password":"` + fReaderHost + `"}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := connectionsOf(res)
	for _, to := range []string{fCluster2, fDB} {
		c := got[fFunc+" -> "+to]
		if !strings.HasPrefix(c, "env (") {
			t.Errorf("%s: %q", to, c)
		}
	}
	for pair, c := range got {
		if strings.HasPrefix(pair, fFunc+" -> ") && !strings.HasPrefix(c, "env (") && !strings.HasPrefix(c, "security_group") && !strings.HasPrefix(c, "secret_ref") {
			t.Errorf("unexpected link %s: %s", pair, c)
		}
	}
	for pair, c := range got {
		if pair == fFunc+" -> "+fDB && (strings.Contains(c, "QUERY_ONLY") || strings.Contains(c, "CRED_ONLY") || strings.Contains(c, "ADO_PWD") || strings.Contains(c, "SPOOF") || strings.Contains(c, "JSON_CRED")) {
			t.Errorf("false positive evidence: %s", c)
		}
	}
	if c := got[fFunc+" -> "+fCluster2]; strings.Contains(c, "QUERY_ONLY") || strings.Contains(c, "SPOOF") {
		t.Errorf("false positive evidence: %s", c)
	}
	text := renderAll(res)
	for _, never := range []string{fDBPassword, fWriterHost, fReaderHost, fDBHost, "postgresql://"} {
		if strings.Contains(text, never) {
			t.Errorf("output contains %q", never)
		}
	}
}

func TestDBHostsFormats(t *testing.T) {
	cases := map[string][]string{
		"jdbc:postgresql://H1.example.com:5432,h2.example.com/db?x=1":                                {"h1.example.com", "h2.example.com"},
		"jdbc:mysql:aws://a.example.com:3306/db":                                                     {"a.example.com"},
		"jdbc:aws-wrapper:postgresql://a.example.com/db":                                             {"a.example.com"},
		"mysql+pymysql://u:p@a.example.com/db":                                                       {"a.example.com"},
		"postgres://u:p@w@a.example.com:5/db":                                                        {"a.example.com"},
		"Host=a.example.com,b.example.com;Username=u":                                                {"a.example.com", "b.example.com"},
		"Data Source=tcp:a.example.com,1433;User ID=u":                                               {"a.example.com"},
		"host=a.example.com port=5432 password='x host=evil.example.com'":                            {"a.example.com"},
		"user=u host=a.example.com dbname=d":                                                         {"a.example.com"},
		`{"db":{"host":"a.example.com","password":"b.example.com"},"url":"mysql://c.example.com/x"}`: {"a.example.com", "c.example.com"},
		"http://a.example.com/?host=b.example.com":                                                   nil,
		"jdbc:oracle:thin://a.example.com":                                                           nil,
		"Server=x;Foo=http://a.example.com":                                                          nil,
		"Password=a host=b.example.com;Server=c.example.com":                                         {"c.example.com"},
		"plain": nil,
	}
	for in, want := range cases {
		got := dbHosts(in)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("dbHosts(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestManagedSecretAndClusterInventory(t *testing.T) {
	res, err := Collect(context.Background(), envClients(map[string]string{"DB_SECRET": fManaged, "OTHER": strings.Replace(fManaged, "AbCdEf", "ZzZzZz", 1)}))
	if err != nil {
		t.Fatal(err)
	}
	// The secret is in no inventory, so only the exact managed reference resolves.
	got := connectionsOf(res)
	if c := got[fFunc+" -> "+fCluster2]; !strings.HasPrefix(c, "secret_ref (RDS managed secret reference") {
		t.Errorf("managed secret link: %q", c)
	}
	n := 0
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			if b.Label == fCluster2 {
				n++
				if b.Kind != lang.KindDatabase {
					t.Errorf("cluster kind %s", b.Kind)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("cluster listed %d times", n)
	}
	if strings.Contains(renderAll(res), "cluster-0a1b2c3d") {
		t.Error("secret ARN reached the output")
	}
	for pair := range got {
		if strings.HasPrefix(pair, fFunc+" -> ") && strings.Contains(pair, "secretsmanager") {
			t.Errorf("secret became a target: %s", pair)
		}
	}
}

func TestClusterDenied(t *testing.T) {
	c := envClients(nil)
	c.Regions[0].RDS = fakeAurora{denied: true}
	res, err := Collect(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if blocksByLabel(res)[fDB].Kind != lang.KindDatabase {
		t.Error("instances lost when clusters are denied")
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "RDS clusters: AccessDenied") {
		t.Errorf("warnings: %v", res.Warnings)
	}
}

func TestSecurityGroupDoesNotReplaceDatabaseProof(t *testing.T) {
	res, err := Collect(context.Background(), relationClients())
	if err != nil {
		t.Fatal(err)
	}
	got := connectionsOf(res)
	// fFunc shares the app group; the SG-only link to the cache is not sql.
	if c := got[fAPI+" -> "+fDB]; !strings.HasPrefix(c, "security_group") {
		t.Errorf("SG-only link: %q", c)
	}
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			if b.Kind == lang.KindConnection && attr(b, lang.AttrVia) == viaSG && attr(b, lang.AttrKind) != "network_allow" {
				t.Errorf("security_group link with kind %s", attr(b, lang.AttrKind))
			}
			if b.Kind == lang.KindConnection && attr(b, lang.AttrFrom) == fFunc && attr(b, lang.AttrTo) == fDB &&
				(attr(b, lang.AttrKind) != "sql" || attr(b, lang.AttrVia) != viaEnv) {
				t.Errorf("config link was collapsed into permissions: %+v", b)
			}
		}
	}
}

func TestS3References(t *testing.T) {
	c := &collector{partition: "aws", kindOf: map[string]lang.Kind{fBucket: lang.KindBucket},
		hosts: map[string]string{}, names: map[string]string{}}
	const b = "demo-assets-111122223333"
	yes := []string{
		"s3://" + b, "s3://" + b + "/k/e/y", "s3a://" + b + "/k", "s3n://" + b,
		"arn:aws:s3:::" + b, "arn:aws:s3:::" + b + "/key",
		b + ".s3.amazonaws.com", "https://" + b + ".s3.amazonaws.com/key?x=1",
		b + ".s3.ap-northeast-2.amazonaws.com", b + ".s3-ap-northeast-2.amazonaws.com",
		b + ".s3.dualstack.ap-northeast-2.amazonaws.com", b + ".s3-accelerate.amazonaws.com", b + ".s3-accelerate.dualstack.amazonaws.com",
		b + ".s3-website-ap-northeast-2.amazonaws.com", b + ".s3-website.ap-northeast-2.amazonaws.com",
		b + ".s3.cn-north-1.amazonaws.com.cn", "https://" + b + ".s3.cn-northwest-1.amazonaws.com.cn:443/",
		"https://s3.amazonaws.com/" + b + "/key", "https://s3.ap-northeast-2.amazonaws.com/" + b, "s3-ap-northeast-2.amazonaws.com/" + b + "/k",
		"https://s3.dualstack.ap-northeast-2.amazonaws.com/" + b, "https://s3.cn-north-1.amazonaws.com.cn/" + b,
	}
	for _, v := range yes {
		if got, ok := c.resolve(v); !ok || got != fBucket {
			t.Errorf("resolve(%q) = %q, %v", v, got, ok)
		}
	}
	no := []string{
		b + ".s3.amazonaws.com.evil.example", "https://" + b + ".s3.amazonaws.com.evil.example/x",
		"evil-" + b + ".s3.amazonaws.com", "s3://evil-" + b, "s3://" + strings.ToUpper(b), "s3://" + b + "x",
		"https://s3.amazonaws.com.evil.example/" + b, "https://evil.example/" + b + ".s3.amazonaws.com",
		"https://user@" + b + ".s3.amazonaws.com", b + ".s3.us-east-1.evil.amazonaws.com", b + ".s3-website.amazonaws.com",
		"https://s3-accelerate.amazonaws.com/" + b, "arn:aws:s3:::" + b + "-other", "arn:aws-cn:s3:::" + b,
		"https://s3.amazonaws.com/other/" + b, "s3://", "https://s3.amazonaws.com/",
	}
	for _, v := range no {
		if got, ok := c.resolve(v); ok {
			t.Errorf("resolve(%q) = %q, want no match", v, got)
		}
	}
	// An ambiguous bare name stays unmatched.
	c.names[b] = ""
	if _, ok := c.resolve(b); ok {
		t.Error("ambiguous name matched")
	}
}

func TestALBAccessLogBucket(t *testing.T) {
	res, err := Collect(context.Background(), envClients(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c := connectionsOf(res)[fLB+" -> "+fLogBucket]; c != "origin (ALB access log bucket)" {
		t.Errorf("access log link: %q", c)
	}
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			if b.Kind == lang.KindConnection && attr(b, lang.AttrTo) == fLogBucket && attr(b, lang.AttrKind) != "s3" {
				t.Errorf("kind %s", attr(b, lang.AttrKind))
			}
		}
	}
	cases := map[string]fakeELBLogs{
		"disabled":       {enabled: "false", bucket: "demo-logs-111122223333"},
		"unknown bucket": {enabled: "true", bucket: "demo-missing-111122223333"},
		"spoofed bucket": {enabled: "true", bucket: "demo-logs-111122223333.s3.amazonaws.com"},
		"empty bucket":   {enabled: "true"},
	}
	for name, f := range cases {
		c := envClients(nil)
		c.Regions[0].ELBv2 = f
		res, err := Collect(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		for pair := range connectionsOf(res) {
			if strings.HasPrefix(pair, fLB+" -> arn:aws:s3") {
				t.Errorf("%s: unexpected link %s", name, pair)
			}
		}
	}
}

func TestALBAccessLogDenied(t *testing.T) {
	c := envClients(nil)
	c.Regions[0].ELBv2 = fakeELBLogs{denied: true}
	res, err := Collect(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "access log buckets skipped: AccessDenied") {
		t.Errorf("warnings: %v", res.Warnings)
	}
	if blocksByLabel(res)[fLB].Kind != lang.KindLoadBalancer {
		t.Error("load balancer lost")
	}
}

func TestCredentialValuesAreNotEvidence(t *testing.T) {
	const b = "demo-assets-111122223333"
	res, err := Collect(context.Background(), envClients(map[string]string{
		"DB_PASSWORD":  fDBHost,
		"ACCESS_TOKEN": "demo-assets-111122223333",
		"ApiKey":       "arn:aws:s3:::" + b,
		"DB_USER":      fDBHost,
		"ASSETS_URL":   "https://example.invalid/?next=arn:aws:s3:::" + b,
		"ASSETS_FRAG":  "https://example.invalid/#arn:aws:s3:::" + b,
		"ASSETS_SEMI":  "https://example.invalid/?a=1;next=arn:aws:s3:::" + b,
		"NESTED_JSON":  `{"cfg":{"password":"` + fDBHost + `","items":[{"user":"` + fDBHost + `"}]}}`,
		"NESTED_HOST":  `{"password":{"host":"` + fDBHost + `"}}`,
		"DSN_CRED":     "user=app password=" + fDBHost,
		"DSN_JSON":     `{"dsn":"password=` + fDBHost + `;user=app"}`,
		"DEEP_JSON":    `{"a":{"a":{"a":{"a":{"a":{"a":{"host":"` + fDBHost + `"}}}}}}}`,
		"DEEP_ARRAY":   `{"host":[[[[[["` + fDBHost + `"]]]]]]}`,
		"BROKEN_JSON":  `{"host":"` + fDBHost + `", nope`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	for pair, c := range connectionsOf(res) {
		if strings.HasPrefix(pair, fFunc+" -> ") && strings.HasPrefix(c, "env (") {
			t.Errorf("env link from credential or non-endpoint value: %s: %s", pair, c)
		}
	}
}

func TestEndpointEvidenceStillMatches(t *testing.T) {
	res, err := Collect(context.Background(), envClients(map[string]string{
		"DATABASE_URL": "postgres://app:pw@" + fDBHost + ":5432/app?sslmode=require",
		"CFG":          `{"db":{"host":"` + fReaderHost + `"},"password":"x"}`,
		"BUCKET_ARN":   "arn:aws:s3:::demo-assets-111122223333",
		"BUCKET_URL":   "https://demo-assets-111122223333.s3.amazonaws.com/k?x=1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := connectionsOf(res)
	for _, to := range []string{fDB, fCluster2, fBucket} {
		if !strings.HasPrefix(got[fFunc+" -> "+to], "env (") {
			t.Errorf("%s: %q", to, got[fFunc+" -> "+to])
		}
	}
}

func TestWithoutCredentialsFailsClosed(t *testing.T) {
	deep := `{"a":{"a":{"a":{"a":{"a":{"a":1}}}}}}`
	for _, v := range []string{deep, `{"a":[[[[[[1]]]]]]}`, `{"host": broken`} {
		if got := withoutCredentials(v); got != "" {
			t.Errorf("withoutCredentials(%q) = %q, want empty", v, got)
		}
	}
	if got := dbHosts(`{"host":[[[[[["a.example.com"]]]]]]}`); len(got) != 0 {
		t.Errorf("deep array hosts: %v", got)
	}
	if got := dbHosts(`{"user":{"host":"a.example.com"}}`); len(got) != 0 {
		t.Errorf("credential subtree hosts: %v", got)
	}
	c := &collector{partition: "aws", kindOf: map[string]lang.Kind{fBucket: lang.KindBucket}, hosts: map[string]string{}, names: map[string]string{}}
	for _, v := range []string{"https://example.invalid/?next=arn:aws:s3:::demo-assets-111122223333", "https://example.invalid/#arn:aws:s3:::demo-assets-111122223333"} {
		if got, ok := c.resolve(v); ok {
			t.Errorf("resolve(%q) = %q", v, got)
		}
	}
}
