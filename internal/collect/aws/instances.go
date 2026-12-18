package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	ectypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// instances reads EC2 instances: where they run, their security groups and
// state. Their addresses are kept as hosts (never written) so a service whose
// configuration names an instance connects to it. Terminated instances are
// left out.
func (c *collector) instances(ctx context.Context, region string, api EC2API) {
	var token *string
	for {
		out, err := api.DescribeInstances(ctx, &ec2.DescribeInstancesInput{NextToken: token})
		if err != nil {
			c.warn(region+" EC2 instances", err)
			return
		}
		for _, r := range out.Reservations {
			for _, in := range r.Instances {
				if in.State != nil && (in.State.Name == ec2types.InstanceStateNameTerminated || in.State.Name == ec2types.InstanceStateNameShuttingDown) {
					continue
				}
				c.instance(region, in)
			}
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

func (c *collector) instance(region string, in ec2types.Instance) {
	id := aws.ToString(in.InstanceId)
	arn := fmt.Sprintf("arn:aws:ec2:%s:%s:instance/%s", region, c.account, id)
	var sgs []string
	for _, g := range in.SecurityGroups {
		sgs = append(sgs, aws.ToString(g.GroupId))
	}
	c.useSGs(arn, sgs)
	title := nameTag(in.Tags, func(t ec2types.Tag) (string, string) { return aws.ToString(t.Key), aws.ToString(t.Value) })
	if title == "" {
		title = id
	}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, title)
	if vpc := aws.ToString(in.VpcId); vpc != "" {
		attrs = observed.Str(attrs, lang.AttrVPC, vpc)
	} else {
		attrs = observed.Str(attrs, lang.AttrAccount, c.account)
	}
	attrs = observed.Str(attrs, "platform", "ec2")
	attrs = observed.Str(attrs, "instance_type", string(in.InstanceType))
	if in.State != nil {
		attrs = observed.Str(attrs, "status", string(in.State.Name))
	}
	attrs = observed.Bool(attrs, "public", aws.ToString(in.PublicIpAddress) != "")
	if p := in.IamInstanceProfile; p != nil {
		attrs = observed.Str(attrs, "task_role", roleName(aws.ToString(p.Arn)))
	}
	if sn := aws.ToString(in.SubnetId); sn != "" {
		attrs = observed.List(attrs, lang.AttrSubnets, []string{sn})
	}
	attrs = observed.List(attrs, lang.AttrSGs, sgs)
	c.add(region, observed.Block{Kind: lang.KindInstance, Label: arn, Attrs: attrs})
	for _, h := range []string{aws.ToString(in.PrivateDnsName), aws.ToString(in.PrivateIpAddress), aws.ToString(in.PublicDnsName), aws.ToString(in.PublicIpAddress)} {
		c.host(h, arn)
	}
}

// serverlessCaches reads ElastiCache Serverless: like a cache cluster, but
// its VPC comes from its subnets and its address is a single endpoint.
func (c *collector) serverlessCaches(ctx context.Context, region string, api ElastiCacheAPI) {
	vpcOfSubnet := c.subnetVPCs(region)
	var token *string
	for {
		out, err := api.DescribeServerlessCaches(ctx, &elasticache.DescribeServerlessCachesInput{NextToken: token})
		if err != nil {
			c.warn(region+" ElastiCache Serverless caches", err)
			return
		}
		for _, sc := range out.ServerlessCaches {
			arn := aws.ToString(sc.ARN)
			c.useSGs(arn, sc.SecurityGroupIds)
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(sc.ServerlessCacheName))
			vpc := ""
			for _, sn := range sc.SubnetIds {
				if v := vpcOfSubnet[sn]; v != "" {
					vpc = v
					break
				}
			}
			if vpc != "" {
				attrs = observed.Str(attrs, lang.AttrVPC, vpc)
			} else {
				attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			}
			attrs = observed.Str(attrs, "platform", "elasticache-serverless")
			attrs = observed.Str(attrs, "engine", aws.ToString(sc.Engine))
			attrs = observed.Str(attrs, "version", aws.ToString(sc.MajorEngineVersion))
			attrs = observed.List(attrs, lang.AttrSubnets, sc.SubnetIds)
			attrs = observed.List(attrs, lang.AttrSGs, sc.SecurityGroupIds)
			c.add(region, observed.Block{Kind: lang.KindCache, Label: arn, Attrs: attrs})
			for _, e := range []*ectypes.Endpoint{sc.Endpoint, sc.ReaderEndpoint} {
				if e != nil {
					c.host(aws.ToString(e.Address), arn)
				}
			}
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}
