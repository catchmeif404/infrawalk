package aws

import (
	"context"
	"net/url"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	ectypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	r53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
)

// Fake account data. 111122223333 is the placeholder account AWS uses in its
// documentation; IPs are private or from the documentation range 203.0.113.0/24.
const (
	fAccount   = "111122223333"
	fRegion    = "ap-northeast-2"
	fVPC       = "vpc-0a1b2c3d4e5f60718"
	fPublic    = "subnet-0aa1111111111111a"
	fPrivate   = "subnet-0bb2222222222222b"
	fNAT       = "nat-0c3c3c3c3c3c3c3c3"
	fNATIP     = "203.0.113.10"
	fSGALB     = "sg-0a10000000000000a"
	fSGApp     = "sg-0a20000000000000b"
	fSGData    = "sg-0a30000000000000c"
	fSGPartner = "sg-0a40000000000000d"
	fCluster   = "arn:aws:ecs:ap-northeast-2:111122223333:cluster/demo-core"
	fAPI       = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api"
	fTaskDef   = "arn:aws:ecs:ap-northeast-2:111122223333:task-definition/demo-api:7"
	fTG        = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:targetgroup/demo-api/0123456789abcdef"
	fLB        = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:loadbalancer/app/demo-alb/0f1e2d3c4b5a6978"
	fListener  = "arn:aws:elasticloadbalancing:ap-northeast-2:111122223333:listener/app/demo-alb/0f1e2d3c4b5a6978/aa11bb22cc33dd44"
	fLBDNS     = "demo-alb-123456789.ap-northeast-2.elb.amazonaws.com"
	fDB        = "arn:aws:rds:ap-northeast-2:111122223333:db:demo-main"
	fCache     = "arn:aws:elasticache:ap-northeast-2:111122223333:replicationgroup:demo-sessions"
	fZone      = "/hostedzone/Z0DEMO000000000"
)

type fakeEC2 struct{}

func (fakeEC2) DescribeVpcs(context.Context, *ec2.DescribeVpcsInput, ...func(*ec2.Options)) (*ec2.DescribeVpcsOutput, error) {
	return &ec2.DescribeVpcsOutput{Vpcs: []ec2types.Vpc{{VpcId: aws.String(fVPC), CidrBlock: aws.String("10.20.0.0/16"),
		Tags: []ec2types.Tag{{Key: aws.String("Name"), Value: aws.String("demo-main")}, {Key: aws.String("team"), Value: aws.String("ignored")}}}}}, nil
}

func (fakeEC2) DescribeSubnets(context.Context, *ec2.DescribeSubnetsInput, ...func(*ec2.Options)) (*ec2.DescribeSubnetsOutput, error) {
	return &ec2.DescribeSubnetsOutput{Subnets: []ec2types.Subnet{
		{SubnetId: aws.String(fPublic), VpcId: aws.String(fVPC), CidrBlock: aws.String("10.20.0.0/24"), AvailabilityZone: aws.String("ap-northeast-2a")},
		{SubnetId: aws.String(fPrivate), VpcId: aws.String(fVPC), CidrBlock: aws.String("10.20.10.0/24"), AvailabilityZone: aws.String("ap-northeast-2a")},
	}}, nil
}

func (fakeEC2) DescribeRouteTables(context.Context, *ec2.DescribeRouteTablesInput, ...func(*ec2.Options)) (*ec2.DescribeRouteTablesOutput, error) {
	return &ec2.DescribeRouteTablesOutput{RouteTables: []ec2types.RouteTable{
		{VpcId: aws.String(fVPC), Associations: []ec2types.RouteTableAssociation{{SubnetId: aws.String(fPublic)}},
			Routes: []ec2types.Route{{DestinationCidrBlock: aws.String("0.0.0.0/0"), GatewayId: aws.String("igw-0123456789abcdef0")}}},
		// The private subnet has no explicit association: it uses the main table.
		{VpcId: aws.String(fVPC), Associations: []ec2types.RouteTableAssociation{{Main: aws.Bool(true)}},
			Routes: []ec2types.Route{{DestinationCidrBlock: aws.String("0.0.0.0/0"), NatGatewayId: aws.String(fNAT)}}},
	}}, nil
}

func (fakeEC2) DescribeNatGateways(context.Context, *ec2.DescribeNatGatewaysInput, ...func(*ec2.Options)) (*ec2.DescribeNatGatewaysOutput, error) {
	return &ec2.DescribeNatGatewaysOutput{NatGateways: []ec2types.NatGateway{
		{NatGatewayId: aws.String(fNAT), SubnetId: aws.String(fPublic), State: ec2types.NatGatewayStateAvailable,
			NatGatewayAddresses: []ec2types.NatGatewayAddress{{PublicIp: aws.String(fNATIP)}}},
		{NatGatewayId: aws.String("nat-0deleted000000000"), State: ec2types.NatGatewayStateDeleted},
	}}, nil
}

func tcp(port int32) (*string, *int32, *int32) {
	return aws.String("tcp"), aws.Int32(port), aws.Int32(port)
}

func (fakeEC2) DescribeSecurityGroups(context.Context, *ec2.DescribeSecurityGroupsInput, ...func(*ec2.Options)) (*ec2.DescribeSecurityGroupsOutput, error) {
	perm := func(port int32) ec2types.IpPermission {
		p, f, t := tcp(port)
		return ec2types.IpPermission{IpProtocol: p, FromPort: f, ToPort: t}
	}
	alb := perm(443)
	alb.IpRanges = []ec2types.IpRange{{CidrIp: aws.String("0.0.0.0/0")}}
	app := perm(8080)
	app.UserIdGroupPairs = []ec2types.UserIdGroupPair{{GroupId: aws.String(fSGALB)}}
	pg := perm(5432)
	pg.UserIdGroupPairs = []ec2types.UserIdGroupPair{{GroupId: aws.String(fSGApp)}}
	redis := perm(6379)
	redis.UserIdGroupPairs = []ec2types.UserIdGroupPair{{GroupId: aws.String(fSGApp)}}
	partner := perm(443)
	partner.IpRanges = []ec2types.IpRange{{CidrIp: aws.String(fNATIP + "/32"), Description: aws.String("our NAT")}}
	return &ec2.DescribeSecurityGroupsOutput{SecurityGroups: []ec2types.SecurityGroup{
		{GroupId: aws.String(fSGALB), GroupName: aws.String("demo-alb"), VpcId: aws.String(fVPC), IpPermissions: []ec2types.IpPermission{alb}},
		{GroupId: aws.String(fSGApp), GroupName: aws.String("demo-app"), VpcId: aws.String(fVPC), IpPermissions: []ec2types.IpPermission{app}},
		{GroupId: aws.String(fSGData), GroupName: aws.String("demo-data"), VpcId: aws.String(fVPC), IpPermissions: []ec2types.IpPermission{pg, redis}},
		{GroupId: aws.String(fSGPartner), GroupName: aws.String("demo-partner"), VpcId: aws.String(fVPC), IpPermissions: []ec2types.IpPermission{partner}},
	}}, nil
}

func (fakeEC2) DescribeInstances(context.Context, *ec2.DescribeInstancesInput, ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	return &ec2.DescribeInstancesOutput{}, nil
}

type fakeECS struct{}

func (fakeECS) ListClusters(context.Context, *ecs.ListClustersInput, ...func(*ecs.Options)) (*ecs.ListClustersOutput, error) {
	return &ecs.ListClustersOutput{ClusterArns: []string{fCluster}}, nil
}

func (fakeECS) DescribeClusters(context.Context, *ecs.DescribeClustersInput, ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error) {
	return &ecs.DescribeClustersOutput{Clusters: []ecstypes.Cluster{{ClusterArn: aws.String(fCluster), ClusterName: aws.String("demo-core")}}}, nil
}

func (fakeECS) ListServices(context.Context, *ecs.ListServicesInput, ...func(*ecs.Options)) (*ecs.ListServicesOutput, error) {
	return &ecs.ListServicesOutput{ServiceArns: []string{fAPI}}, nil
}

func (fakeECS) DescribeServices(context.Context, *ecs.DescribeServicesInput, ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error) {
	return &ecs.DescribeServicesOutput{Services: []ecstypes.Service{{
		ServiceArn: aws.String(fAPI), ServiceName: aws.String("demo-api"), DesiredCount: 2, TaskDefinition: aws.String(fTaskDef),
		NetworkConfiguration: &ecstypes.NetworkConfiguration{AwsvpcConfiguration: &ecstypes.AwsVpcConfiguration{
			Subnets: []string{fPrivate}, SecurityGroups: []string{fSGApp}}},
		LoadBalancers: []ecstypes.LoadBalancer{{TargetGroupArn: aws.String(fTG)}},
	}}}, nil
}

func (fakeECS) DescribeTaskDefinition(context.Context, *ecs.DescribeTaskDefinitionInput, ...func(*ecs.Options)) (*ecs.DescribeTaskDefinitionOutput, error) {
	return &ecs.DescribeTaskDefinitionOutput{TaskDefinition: &ecstypes.TaskDefinition{
		TaskRoleArn:      aws.String("arn:aws:iam::111122223333:role/demo-api-task"),
		ExecutionRoleArn: aws.String("arn:aws:iam::111122223333:role/demo-ecs-execution"),
		ContainerDefinitions: []ecstypes.ContainerDefinition{{
			Image: aws.String("111122223333.dkr.ecr.ap-northeast-2.amazonaws.com/demo-api:1.4.2"),
			// Environment values must never reach the observed file.
			Environment: []ecstypes.KeyValuePair{{Name: aws.String("DB_PASSWORD"), Value: aws.String("plain-text-value-that-must-not-leak")}},
			Secrets: []ecstypes.Secret{
				{Name: aws.String("DATABASE_URL"), ValueFrom: aws.String("arn:aws:secretsmanager:ap-northeast-2:111122223333:secret:demo/api/database-url-AbCdEf")},
				{Name: aws.String("PAY_KEY"), ValueFrom: aws.String("arn:aws:ssm:ap-northeast-2:111122223333:parameter/demo/api/pay-key")},
			},
		}},
	}}, nil
}

type fakeELB struct{}

func (fakeELB) DescribeLoadBalancers(context.Context, *elbv2.DescribeLoadBalancersInput, ...func(*elbv2.Options)) (*elbv2.DescribeLoadBalancersOutput, error) {
	return &elbv2.DescribeLoadBalancersOutput{LoadBalancers: []elbtypes.LoadBalancer{{
		LoadBalancerArn: aws.String(fLB), LoadBalancerName: aws.String("demo-alb"), VpcId: aws.String(fVPC),
		Scheme: elbtypes.LoadBalancerSchemeEnumInternetFacing, DNSName: aws.String(fLBDNS),
		AvailabilityZones: []elbtypes.AvailabilityZone{{SubnetId: aws.String(fPublic)}}, SecurityGroups: []string{fSGALB},
	}}}, nil
}

func (fakeELB) DescribeListeners(context.Context, *elbv2.DescribeListenersInput, ...func(*elbv2.Options)) (*elbv2.DescribeListenersOutput, error) {
	return &elbv2.DescribeListenersOutput{Listeners: []elbtypes.Listener{{ListenerArn: aws.String(fListener), Port: aws.Int32(443), Protocol: elbtypes.ProtocolEnumHttps}}}, nil
}

func (fakeELB) DescribeRules(context.Context, *elbv2.DescribeRulesInput, ...func(*elbv2.Options)) (*elbv2.DescribeRulesOutput, error) {
	return &elbv2.DescribeRulesOutput{Rules: []elbtypes.Rule{
		{Priority: aws.String("default"), Actions: []elbtypes.Action{{Type: elbtypes.ActionTypeEnumFixedResponse}}},
		{Priority: aws.String("10"),
			Conditions: []elbtypes.RuleCondition{{Field: aws.String("host-header"), HostHeaderConfig: &elbtypes.HostHeaderConditionConfig{Values: []string{"api.demo.example"}}}},
			Actions:    []elbtypes.Action{{Type: elbtypes.ActionTypeEnumForward, TargetGroupArn: aws.String(fTG)}}},
	}}, nil
}

type fakeRDS struct{}

func (fakeRDS) DescribeDBInstances(context.Context, *rds.DescribeDBInstancesInput, ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error) {
	return &rds.DescribeDBInstancesOutput{DBInstances: []rdstypes.DBInstance{{
		DBInstanceArn: aws.String(fDB), DBInstanceIdentifier: aws.String("demo-main"), Engine: aws.String("postgres"),
		EngineVersion: aws.String("16.4"), DBInstanceClass: aws.String("db.t4g.medium"), PubliclyAccessible: aws.Bool(false),
		DBSubnetGroup:     &rdstypes.DBSubnetGroup{VpcId: aws.String(fVPC), Subnets: []rdstypes.Subnet{{SubnetIdentifier: aws.String(fPrivate)}}},
		VpcSecurityGroups: []rdstypes.VpcSecurityGroupMembership{{VpcSecurityGroupId: aws.String(fSGData)}, {VpcSecurityGroupId: aws.String(fSGPartner)}},
	}}}, nil
}

type fakeCache struct{}

func (fakeCache) DescribeCacheClusters(context.Context, *elasticache.DescribeCacheClustersInput, ...func(*elasticache.Options)) (*elasticache.DescribeCacheClustersOutput, error) {
	return &elasticache.DescribeCacheClustersOutput{CacheClusters: []ectypes.CacheCluster{{
		CacheClusterId: aws.String("demo-sessions-001"), ReplicationGroupId: aws.String("demo-sessions"), EngineVersion: aws.String("7.1"),
		CacheSubnetGroupName: aws.String("demo-cache"), SecurityGroups: []ectypes.SecurityGroupMembership{{SecurityGroupId: aws.String(fSGData)}},
	}}}, nil
}

func (fakeCache) DescribeReplicationGroups(context.Context, *elasticache.DescribeReplicationGroupsInput, ...func(*elasticache.Options)) (*elasticache.DescribeReplicationGroupsOutput, error) {
	return &elasticache.DescribeReplicationGroupsOutput{ReplicationGroups: []ectypes.ReplicationGroup{{
		ARN: aws.String(fCache), ReplicationGroupId: aws.String("demo-sessions"), Engine: aws.String("redis"), CacheNodeType: aws.String("cache.t4g.micro"),
	}}}, nil
}

func (fakeCache) DescribeCacheSubnetGroups(context.Context, *elasticache.DescribeCacheSubnetGroupsInput, ...func(*elasticache.Options)) (*elasticache.DescribeCacheSubnetGroupsOutput, error) {
	return &elasticache.DescribeCacheSubnetGroupsOutput{CacheSubnetGroups: []ectypes.CacheSubnetGroup{{
		CacheSubnetGroupName: aws.String("demo-cache"), VpcId: aws.String(fVPC), Subnets: []ectypes.Subnet{{SubnetIdentifier: aws.String(fPrivate)}},
	}}}, nil
}

func (fakeCache) DescribeServerlessCaches(context.Context, *elasticache.DescribeServerlessCachesInput, ...func(*elasticache.Options)) (*elasticache.DescribeServerlessCachesOutput, error) {
	return &elasticache.DescribeServerlessCachesOutput{}, nil
}

type fakeSTS struct{}

func (fakeSTS) GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	return &sts.GetCallerIdentityOutput{Account: aws.String(fAccount)}, nil
}

type fakeIAM struct{}

func (fakeIAM) ListAccountAliases(context.Context, *iam.ListAccountAliasesInput, ...func(*iam.Options)) (*iam.ListAccountAliasesOutput, error) {
	return &iam.ListAccountAliasesOutput{AccountAliases: []string{"demo-prod"}}, nil
}

func trust(principal string) *string {
	return aws.String(url.QueryEscape(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":` + principal + `,"Action":"sts:AssumeRole"}]}`))
}

func (fakeIAM) ListRoles(context.Context, *iam.ListRolesInput, ...func(*iam.Options)) (*iam.ListRolesOutput, error) {
	return &iam.ListRolesOutput{Roles: []iamtypes.Role{
		{RoleName: aws.String("demo-api-task"), Arn: aws.String("arn:aws:iam::111122223333:role/demo-api-task"), AssumeRolePolicyDocument: trust(`{"Service":"ecs-tasks.amazonaws.com"}`)},
		{RoleName: aws.String("demo-ecs-execution"), Arn: aws.String("arn:aws:iam::111122223333:role/demo-ecs-execution"), AssumeRolePolicyDocument: trust(`{"Service":["ecs-tasks.amazonaws.com"]}`)},
		{RoleName: aws.String("demo-deploy"), Arn: aws.String("arn:aws:iam::111122223333:role/demo-deploy"),
			AssumeRolePolicyDocument: trust(`{"Federated":"arn:aws:iam::111122223333:oidc-provider/token.actions.githubusercontent.com"}`)},
		// Not used by a service and not federated: left out.
		{RoleName: aws.String("AWSServiceRoleForSupport"), Arn: aws.String("arn:aws:iam::111122223333:role/aws-service-role/support.amazonaws.com/AWSServiceRoleForSupport"),
			AssumeRolePolicyDocument: trust(`{"Service":"support.amazonaws.com"}`)},
	}}, nil
}

type fakeR53 struct{}

func (fakeR53) ListHostedZones(context.Context, *route53.ListHostedZonesInput, ...func(*route53.Options)) (*route53.ListHostedZonesOutput, error) {
	return &route53.ListHostedZonesOutput{HostedZones: []r53types.HostedZone{{Id: aws.String(fZone), Name: aws.String("demo.example.")}}}, nil
}

func (fakeR53) ListResourceRecordSets(context.Context, *route53.ListResourceRecordSetsInput, ...func(*route53.Options)) (*route53.ListResourceRecordSetsOutput, error) {
	return &route53.ListResourceRecordSetsOutput{ResourceRecordSets: []r53types.ResourceRecordSet{
		{Name: aws.String("api.demo.example."), Type: r53types.RRTypeA, AliasTarget: &r53types.AliasTarget{DNSName: aws.String("dualstack." + fLBDNS + ".")}},
		{Name: aws.String("mail.demo.example."), Type: r53types.RRTypeA, ResourceRecords: []r53types.ResourceRecord{{Value: aws.String("203.0.113.25")}}},
		{Name: aws.String("demo.example."), Type: r53types.RRTypeTxt, ResourceRecords: []r53types.ResourceRecord{{Value: aws.String(`"verification=kept-out"`)}}},
	}}, nil
}

type fakeAPIError struct{ code string }

func (e fakeAPIError) Error() string                 { return e.code }
func (e fakeAPIError) ErrorCode() string             { return e.code }
func (e fakeAPIError) ErrorMessage() string          { return e.code }
func (e fakeAPIError) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

type fakeS3 struct{}

func (fakeS3) ListBuckets(context.Context, *s3.ListBucketsInput, ...func(*s3.Options)) (*s3.ListBucketsOutput, error) {
	return &s3.ListBucketsOutput{Buckets: []s3types.Bucket{
		{Name: aws.String("demo-assets-111122223333"), BucketRegion: aws.String(fRegion)},
		{Name: aws.String("demo-logs-111122223333"), BucketRegion: aws.String(fRegion)},
	}}, nil
}

func (fakeS3) GetPublicAccessBlock(_ context.Context, in *s3.GetPublicAccessBlockInput, _ ...func(*s3.Options)) (*s3.GetPublicAccessBlockOutput, error) {
	if aws.ToString(in.Bucket) == "demo-logs-111122223333" {
		return nil, fakeAPIError{code: noPublicAccessBlock}
	}
	on := aws.Bool(true)
	return &s3.GetPublicAccessBlockOutput{PublicAccessBlockConfiguration: &s3types.PublicAccessBlockConfiguration{
		BlockPublicAcls: on, BlockPublicPolicy: on, IgnorePublicAcls: on, RestrictPublicBuckets: on}}, nil
}

// deniedRDS simulates a role without RDS permission.
type deniedRDS struct{}

func (deniedRDS) DescribeDBInstances(context.Context, *rds.DescribeDBInstancesInput, ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error) {
	return nil, fakeAPIError{code: "AccessDenied"}
}

func fakeClients() Clients {
	return Clients{
		STS: fakeSTS{}, IAM: fakeIAM{}, Route53: fakeR53{}, S3: fakeS3{},
		S3ForRegion: func(string) S3API { return fakeS3{} },
		Regions:     []RegionalClients{{Region: fRegion, EC2: fakeEC2{}, ECS: fakeECS{}, ELBv2: fakeELB{}, RDS: fakeRDS{}, ElastiCache: fakeCache{}}},
	}
}
