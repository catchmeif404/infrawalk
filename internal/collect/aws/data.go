package aws

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	ectypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

func (c *collector) databases(ctx context.Context, region string, api RDSAPI) {
	vpcOfCluster := map[string]string{}
	defer c.dbClusters(ctx, region, api, vpcOfCluster)
	var marker *string
	for {
		out, err := api.DescribeDBInstances(ctx, &rds.DescribeDBInstancesInput{Marker: marker})
		if err != nil {
			c.warn(region+" RDS instances", err)
			return
		}
		for _, db := range out.DBInstances {
			arn := aws.ToString(db.DBInstanceArn)
			var subnets, sgs []string
			var vpc string
			if g := db.DBSubnetGroup; g != nil {
				vpc = aws.ToString(g.VpcId)
				for _, s := range g.Subnets {
					subnets = append(subnets, aws.ToString(s.SubnetIdentifier))
				}
			}
			for _, sg := range db.VpcSecurityGroups {
				sgs = append(sgs, aws.ToString(sg.VpcSecurityGroupId))
			}
			c.useSGs(arn, sgs)
			if id := aws.ToString(db.DBClusterIdentifier); id != "" && vpc != "" {
				vpcOfCluster[id] = vpc
			}
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(db.DBInstanceIdentifier))
			attrs = observed.Str(attrs, lang.AttrVPC, vpc)
			attrs = observed.Str(attrs, "engine", aws.ToString(db.Engine))
			attrs = observed.Str(attrs, "version", aws.ToString(db.EngineVersion))
			attrs = observed.Str(attrs, "class", aws.ToString(db.DBInstanceClass))
			attrs = observed.Bool(attrs, "public", aws.ToBool(db.PubliclyAccessible))
			attrs = observed.List(attrs, lang.AttrSubnets, subnets)
			attrs = observed.List(attrs, lang.AttrSGs, sgs)
			c.add(region, observed.Block{Kind: lang.KindDatabase, Label: arn, Attrs: attrs})
			if secret := db.MasterUserSecret; secret != nil && aws.ToString(secret.SecretArn) != "" {
				register(c.managedDB, aws.ToString(secret.SecretArn), arn)
			}
			if db.Endpoint != nil {
				c.host(aws.ToString(db.Endpoint.Address), arn)
			}
		}
		if marker = out.Marker; marker == nil {
			return
		}
	}
}

// dbClusters reads cluster writer and reader endpoints and the master secret
// reference. It needs the optional RDSClusterAPI; a denial is a warning and
// the instances already read stay. A cluster already known is not added twice.
func (c *collector) dbClusters(ctx context.Context, region string, api RDSAPI, vpcOfCluster map[string]string) {
	clusters, ok := api.(RDSClusterAPI)
	if !ok {
		return
	}
	var marker *string
	for {
		out, err := clusters.DescribeDBClusters(ctx, &rds.DescribeDBClustersInput{Marker: marker})
		if err != nil {
			c.warn(region+" RDS clusters", err)
			return
		}
		for _, cl := range out.DBClusters {
			arn := aws.ToString(cl.DBClusterArn)
			if arn == "" || c.kindOf[arn] != "" {
				continue
			}
			vpc := vpcOfCluster[aws.ToString(cl.DBClusterIdentifier)]
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(cl.DBClusterIdentifier))
			if vpc != "" {
				attrs = observed.Str(attrs, lang.AttrVPC, vpc)
			} else {
				attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			}
			attrs = observed.Str(attrs, "engine", aws.ToString(cl.Engine))
			attrs = observed.Str(attrs, "version", aws.ToString(cl.EngineVersion))
			c.add(region, observed.Block{Kind: lang.KindDatabase, Label: arn, Attrs: attrs})
			c.host(aws.ToString(cl.Endpoint), arn)
			c.host(aws.ToString(cl.ReaderEndpoint), arn)
			if secret := cl.MasterUserSecret; secret != nil && aws.ToString(secret.SecretArn) != "" {
				register(c.managedDB, aws.ToString(secret.SecretArn), arn)
			}
		}
		if marker = out.Marker; marker == nil {
			return
		}
	}
}

type subnetGroup struct {
	vpc     string
	subnets []string
}

// caches writes one block per replication group, plus one per cache cluster
// that belongs to no group (Memcached, single-node Redis).
func (c *collector) caches(ctx context.Context, region string, api ElastiCacheAPI) {
	defer c.serverlessCaches(ctx, region, api)
	groups := c.cacheSubnetGroups(ctx, region, api)

	var clusters []ectypes.CacheCluster
	var marker *string
	for {
		out, err := api.DescribeCacheClusters(ctx, &elasticache.DescribeCacheClustersInput{Marker: marker, ShowCacheNodeInfo: aws.Bool(true)})
		if err != nil {
			c.warn(region+" ElastiCache clusters", err)
			return
		}
		clusters = append(clusters, out.CacheClusters...)
		if marker = out.Marker; marker == nil {
			break
		}
	}
	memberHosts := map[string][]string{}
	firstMember := map[string]ectypes.CacheCluster{}
	for _, cl := range clusters {
		rg := aws.ToString(cl.ReplicationGroupId)
		for _, node := range cl.CacheNodes {
			if node.Endpoint == nil {
				continue
			}
			h := aws.ToString(node.Endpoint.Address)
			if rg == "" {
				c.host(h, aws.ToString(cl.ARN))
			} else {
				memberHosts[rg] = append(memberHosts[rg], h)
			}
		}
		if rg == "" {
			c.cacheBlock(region, aws.ToString(cl.ARN), aws.ToString(cl.CacheClusterId), aws.ToString(cl.Engine), aws.ToString(cl.EngineVersion), aws.ToString(cl.CacheNodeType), cl, groups)
			if e := cl.ConfigurationEndpoint; e != nil {
				c.host(aws.ToString(e.Address), aws.ToString(cl.ARN))
			}
			continue
		}
		if _, seen := firstMember[rg]; !seen {
			firstMember[rg] = cl
		}
	}

	marker = nil
	for {
		out, err := api.DescribeReplicationGroups(ctx, &elasticache.DescribeReplicationGroupsInput{Marker: marker})
		if err != nil {
			c.warn(region+" ElastiCache replication groups", err)
			return
		}
		for _, rg := range out.ReplicationGroups {
			id := aws.ToString(rg.ReplicationGroupId)
			member := firstMember[id]
			for _, h := range memberHosts[id] {
				c.host(h, aws.ToString(rg.ARN))
			}
			c.cacheBlock(region, aws.ToString(rg.ARN), id, aws.ToString(rg.Engine), aws.ToString(member.EngineVersion), aws.ToString(rg.CacheNodeType), member, groups)
			if e := rg.ConfigurationEndpoint; e != nil {
				c.host(aws.ToString(e.Address), aws.ToString(rg.ARN))
			}
			for _, ng := range rg.NodeGroups {
				for _, e := range []*ectypes.Endpoint{ng.PrimaryEndpoint, ng.ReaderEndpoint} {
					if e != nil {
						c.host(aws.ToString(e.Address), aws.ToString(rg.ARN))
					}
				}
			}
		}
		if marker = out.Marker; marker == nil {
			return
		}
	}
}

func (c *collector) cacheBlock(region, arn, name, engine, version, nodeType string, member ectypes.CacheCluster, groups map[string]subnetGroup) {
	var sgs []string
	for _, sg := range member.SecurityGroups {
		sgs = append(sgs, aws.ToString(sg.SecurityGroupId))
	}
	g := groups[aws.ToString(member.CacheSubnetGroupName)]
	c.useSGs(arn, sgs)
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, name)
	attrs = observed.Str(attrs, lang.AttrVPC, g.vpc)
	attrs = observed.Str(attrs, "engine", engine)
	attrs = observed.Str(attrs, "version", version)
	attrs = observed.Str(attrs, "node_type", nodeType)
	attrs = observed.List(attrs, lang.AttrSubnets, g.subnets)
	attrs = observed.List(attrs, lang.AttrSGs, sgs)
	c.add(region, observed.Block{Kind: lang.KindCache, Label: arn, Attrs: attrs})
}

func (c *collector) cacheSubnetGroups(ctx context.Context, region string, api ElastiCacheAPI) map[string]subnetGroup {
	out := map[string]subnetGroup{}
	var marker *string
	for {
		res, err := api.DescribeCacheSubnetGroups(ctx, &elasticache.DescribeCacheSubnetGroupsInput{Marker: marker})
		if err != nil {
			c.warn(region+" ElastiCache subnet groups", err)
			return out
		}
		for _, g := range res.CacheSubnetGroups {
			sg := subnetGroup{vpc: aws.ToString(g.VpcId)}
			for _, s := range g.Subnets {
				sg.subnets = append(sg.subnets, aws.ToString(s.SubnetIdentifier))
			}
			out[aws.ToString(g.CacheSubnetGroupName)] = sg
		}
		if marker = res.Marker; marker == nil {
			return out
		}
	}
}
