package aws

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

const (
	anywhereIPv4   = "0.0.0.0/0"
	allProtocols   = "-1"
	allLabel       = "all"
	natStateActive = ec2types.NatGatewayStateAvailable
)

func ec2Name(t ec2types.Tag) (string, string) { return aws.ToString(t.Key), aws.ToString(t.Value) }

func (c *collector) network(ctx context.Context, region string, api EC2API) {
	var vpcs []ec2types.Vpc
	var token *string
	for {
		out, err := api.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{NextToken: token})
		if err != nil {
			c.warn(region+" VPCs", err)
			return
		}
		vpcs = append(vpcs, out.Vpcs...)
		if token = out.NextToken; token == nil {
			break
		}
	}
	for _, v := range vpcs {
		var attrs []observed.Attr
		attrs = observed.Str(attrs, lang.AttrTitle, nameTag(v.Tags, ec2Name))
		attrs = observed.Str(attrs, lang.AttrAccount, c.account)
		attrs = observed.Str(attrs, "cidr", aws.ToString(v.CidrBlock))
		attrs = observed.Str(attrs, "region", region)
		c.add(region, observed.Block{Kind: lang.KindVPC, Label: aws.ToString(v.VpcId), Attrs: attrs})
	}

	routes := c.routeTables(ctx, region, api)
	c.natGateways(ctx, region, api)
	c.subnets(ctx, region, api, routes)
	c.securityGroups(ctx, region, api)
}

// subnetRoute says where a subnet's default route goes.
type subnetRoute struct {
	internet bool
	nat      string
}

type routeIndex struct {
	bySubnet map[string]subnetRoute
	mainOf   map[string]subnetRoute // VPC ID -> main route table
}

func (c *collector) routeTables(ctx context.Context, region string, api EC2API) routeIndex {
	idx := routeIndex{bySubnet: map[string]subnetRoute{}, mainOf: map[string]subnetRoute{}}
	var token *string
	for {
		out, err := api.DescribeRouteTables(ctx, &ec2.DescribeRouteTablesInput{NextToken: token})
		if err != nil {
			c.warn(region+" route tables", err)
			return idx
		}
		for _, rt := range out.RouteTables {
			var sr subnetRoute
			for _, r := range rt.Routes {
				if aws.ToString(r.DestinationCidrBlock) != anywhereIPv4 {
					continue
				}
				if strings.HasPrefix(aws.ToString(r.GatewayId), "igw-") {
					sr.internet = true
				}
				if r.NatGatewayId != nil {
					sr.nat = aws.ToString(r.NatGatewayId)
				}
			}
			for _, a := range rt.Associations {
				if aws.ToBool(a.Main) {
					idx.mainOf[aws.ToString(rt.VpcId)] = sr
				}
				if a.SubnetId != nil {
					idx.bySubnet[aws.ToString(a.SubnetId)] = sr
				}
			}
		}
		if token = out.NextToken; token == nil {
			return idx
		}
	}
}

func (c *collector) subnets(ctx context.Context, region string, api EC2API, routes routeIndex) {
	var token *string
	for {
		out, err := api.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{NextToken: token})
		if err != nil {
			c.warn(region+" subnets", err)
			return
		}
		for _, s := range out.Subnets {
			id := aws.ToString(s.SubnetId)
			sr, ok := routes.bySubnet[id]
			if !ok {
				sr = routes.mainOf[aws.ToString(s.VpcId)]
			}
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, nameTag(s.Tags, ec2Name))
			attrs = observed.Str(attrs, lang.AttrVPC, aws.ToString(s.VpcId))
			attrs = observed.Str(attrs, "cidr", aws.ToString(s.CidrBlock))
			attrs = observed.Str(attrs, "az", aws.ToString(s.AvailabilityZone))
			attrs = observed.Bool(attrs, "internet", sr.internet)
			attrs = observed.Str(attrs, "nat", sr.nat)
			c.add(region, observed.Block{Kind: lang.KindSubnet, Label: id, Attrs: attrs})
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

func (c *collector) natGateways(ctx context.Context, region string, api EC2API) {
	var token *string
	for {
		out, err := api.DescribeNatGateways(ctx, &ec2.DescribeNatGatewaysInput{NextToken: token})
		if err != nil {
			c.warn(region+" NAT gateways", err)
			return
		}
		for _, n := range out.NatGateways {
			if n.State != natStateActive {
				continue
			}
			id := aws.ToString(n.NatGatewayId)
			var ips []string
			for _, a := range n.NatGatewayAddresses {
				if ip := aws.ToString(a.PublicIp); ip != "" {
					ips = append(ips, ip)
					c.natByIP[ip] = id
				}
			}
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, nameTag(n.Tags, ec2Name))
			attrs = observed.Str(attrs, lang.AttrSubnet, aws.ToString(n.SubnetId))
			attrs = observed.List(attrs, "public_ips", ips)
			c.add(region, observed.Block{Kind: lang.KindNAT, Label: id, Attrs: attrs})
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

func (c *collector) securityGroups(ctx context.Context, region string, api EC2API) {
	var token *string
	for {
		out, err := api.DescribeSecurityGroups(ctx, &ec2.DescribeSecurityGroupsInput{NextToken: token})
		if err != nil {
			c.warn(region+" security groups", err)
			return
		}
		for _, g := range out.SecurityGroups {
			id := aws.ToString(g.GroupId)
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(g.GroupName))
			attrs = observed.Str(attrs, lang.AttrVPC, aws.ToString(g.VpcId))
			attrs = observed.Str(attrs, "description", aws.ToString(g.Description))
			var nested []observed.Nested
			for _, p := range g.IpPermissions {
				proto, ports := protocolPorts(p)
				add := func(r sgRule, desc string) {
					c.sgRules[id] = append(c.sgRules[id], r)
					var a []observed.Attr
					a = observed.Str(a, "protocol", r.Protocol)
					a = observed.Str(a, "ports", r.Ports)
					a = observed.Str(a, lang.AttrFrom, r.FromSG)
					a = observed.Str(a, "cidr", r.CIDR)
					a = observed.Str(a, "description", desc)
					nested = append(nested, observed.Nested{Type: "inbound", Attrs: a})
				}
				for _, pair := range p.UserIdGroupPairs {
					add(sgRule{Protocol: proto, Ports: ports, FromSG: aws.ToString(pair.GroupId)}, aws.ToString(pair.Description))
				}
				for _, rng := range p.IpRanges {
					add(sgRule{Protocol: proto, Ports: ports, CIDR: aws.ToString(rng.CidrIp)}, aws.ToString(rng.Description))
				}
				for _, rng := range p.Ipv6Ranges {
					add(sgRule{Protocol: proto, Ports: ports, CIDR: aws.ToString(rng.CidrIpv6)}, aws.ToString(rng.Description))
				}
				for _, pl := range p.PrefixListIds {
					add(sgRule{Protocol: proto, Ports: ports, CIDR: aws.ToString(pl.PrefixListId)}, aws.ToString(pl.Description))
				}
			}
			c.add(region, observed.Block{Kind: lang.KindSecurityGroup, Label: id, Attrs: attrs, Nested: nested})
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

// protocolPorts renders an IP permission as ("tcp", "443") or ("all", "all").
func protocolPorts(p ec2types.IpPermission) (string, string) {
	proto := aws.ToString(p.IpProtocol)
	if proto == allProtocols {
		return allLabel, allLabel
	}
	from, to := aws.ToInt32(p.FromPort), aws.ToInt32(p.ToPort)
	switch {
	case p.FromPort == nil:
		return proto, allLabel
	case from == to:
		return proto, fmt.Sprint(from)
	default:
		return proto, fmt.Sprintf("%d-%d", from, to)
	}
}
