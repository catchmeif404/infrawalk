package aws

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// ecsDescribeBatch is the most services DescribeServices accepts at once.
const ecsDescribeBatch = 10

const engineECS = "ecs"

func (c *collector) containers(ctx context.Context, region string, api ECSAPI) {
	var clusterARNs []string
	var token *string
	for {
		out, err := api.ListClusters(ctx, &ecs.ListClustersInput{NextToken: token})
		if err != nil {
			c.warn(region+" ECS clusters", err)
			return
		}
		clusterARNs = append(clusterARNs, out.ClusterArns...)
		if token = out.NextToken; token == nil {
			break
		}
	}
	if len(clusterARNs) == 0 {
		return
	}
	names := map[string]string{}
	for i := 0; i < len(clusterARNs); i += 100 {
		batch := clusterARNs[i:min(i+100, len(clusterARNs))]
		out, err := api.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: batch})
		if err != nil {
			c.warn(region+" ECS clusters", err)
			continue
		}
		for _, cl := range out.Clusters {
			names[aws.ToString(cl.ClusterArn)] = aws.ToString(cl.ClusterName)
		}
	}
	vpcOfSubnet := c.subnetVPCs(region)
	for _, arn := range clusterARNs {
		vpcs := c.services(ctx, region, api, arn, vpcOfSubnet)
		var attrs []observed.Attr
		attrs = observed.Str(attrs, lang.AttrTitle, names[arn])
		// A cluster has no VPC of its own; it sits in the VPC its services
		// use. A cluster with services in several VPCs takes the first.
		if len(vpcs) > 0 {
			attrs = observed.Str(attrs, lang.AttrVPC, vpcs[0])
		}
		attrs = observed.Str(attrs, "engine", engineECS)
		c.add(region, observed.Block{Kind: lang.KindCluster, Label: arn, Attrs: attrs})
	}
}

// subnetVPCs maps subnet ID to VPC ID from the blocks read so far.
func (c *collector) subnetVPCs(region string) map[string]string {
	out := map[string]string{}
	for _, b := range c.blocks[region] {
		if b.Kind != lang.KindSubnet {
			continue
		}
		for _, a := range b.Attrs {
			if a.Name == lang.AttrVPC {
				out[b.Label] = a.Value.AsString()
			}
		}
	}
	return out
}

// services reads the services of one cluster and returns the VPCs they use.
func (c *collector) services(ctx context.Context, region string, api ECSAPI, cluster string, vpcOfSubnet map[string]string) []string {
	var arns []string
	var token *string
	for {
		out, err := api.ListServices(ctx, &ecs.ListServicesInput{Cluster: aws.String(cluster), NextToken: token})
		if err != nil {
			c.warn(region+" ECS services of "+shortID(cluster), err)
			return nil
		}
		arns = append(arns, out.ServiceArns...)
		if token = out.NextToken; token == nil {
			break
		}
	}
	var vpcs []string
	for i := 0; i < len(arns); i += ecsDescribeBatch {
		batch := arns[i:min(i+ecsDescribeBatch, len(arns))]
		out, err := api.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: aws.String(cluster), Services: batch})
		if err != nil {
			c.warn(region+" ECS services of "+shortID(cluster), err)
			continue
		}
		for _, s := range out.Services {
			vpcs = append(vpcs, c.service(ctx, region, api, cluster, s, vpcOfSubnet)...)
		}
	}
	return uniq(vpcs)
}

func (c *collector) service(ctx context.Context, region string, api ECSAPI, cluster string, s ecstypes.Service, vpcOfSubnet map[string]string) []string {
	arn := aws.ToString(s.ServiceArn)
	var subnets, sgs, vpcs []string
	if nc := s.NetworkConfiguration; nc != nil && nc.AwsvpcConfiguration != nil {
		subnets = nc.AwsvpcConfiguration.Subnets
		sgs = nc.AwsvpcConfiguration.SecurityGroups
	}
	for _, sn := range subnets {
		vpcs = append(vpcs, vpcOfSubnet[sn])
	}
	for _, lb := range s.LoadBalancers {
		if tg := aws.ToString(lb.TargetGroupArn); tg != "" {
			c.serviceByTargetGroup[tg] = arn
		}
	}
	c.useSGs(arn, sgs)

	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(s.ServiceName))
	attrs = observed.Str(attrs, lang.AttrCluster, cluster)
	if td := aws.ToString(s.TaskDefinition); td != "" {
		attrs = append(attrs, c.taskDefinition(ctx, region, api, td, arn)...)
	}
	attrs = observed.Num(attrs, "desired", int64(s.DesiredCount))
	attrs = observed.List(attrs, lang.AttrSubnets, subnets)
	attrs = observed.List(attrs, lang.AttrSGs, sgs)
	c.add(region, observed.Block{Kind: lang.KindService, Label: arn, Attrs: attrs})
	return vpcs
}

// taskDefinition keeps the image, role names and secret names. Environment
// variables are never written to the file (they often hold secrets); their
// values are only matched in memory against known resources.
func (c *collector) taskDefinition(ctx context.Context, region string, api ECSAPI, arn, service string) []observed.Attr {
	out, err := api.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: aws.String(arn)})
	if err != nil || out.TaskDefinition == nil {
		if err != nil {
			c.warn(region+" task definition "+shortID(arn), err)
		}
		return nil
	}
	td := out.TaskDefinition
	var attrs []observed.Attr
	var image string
	var secretNames []string
	for _, cd := range td.ContainerDefinitions {
		if image == "" && (cd.Essential == nil || aws.ToBool(cd.Essential)) {
			image = aws.ToString(cd.Image)
		}
		if img := aws.ToString(cd.Image); img != "" {
			c.imageSource(service, img)
		}
		for _, s := range cd.Secrets {
			c.secretRef(region, service, aws.ToString(s.Name), aws.ToString(s.ValueFrom))
			secretNames = append(secretNames, SecretName(aws.ToString(s.ValueFrom)))
		}
		for _, file := range cd.EnvironmentFiles {
			bucket, _, _ := strings.Cut(aws.ToString(file.Value), "/")
			if strings.HasPrefix(bucket, "arn:"+c.partition+":s3:::") {
				c.pend(service, bucket, "s3", "env", "ECS environment file")
			}
		}
		for _, kv := range cd.Environment {
			c.env = append(c.env, envVar{owner: service, name: aws.ToString(kv.Name), value: aws.ToString(kv.Value), where: "task definition " + shortID(arn)})
		}
	}
	taskRole, execRole := roleName(aws.ToString(td.TaskRoleArn)), roleName(aws.ToString(td.ExecutionRoleArn))
	c.usedRoles[taskRole], c.usedRoles[execRole] = true, true
	delete(c.usedRoles, "")
	attrs = observed.Str(attrs, "image", image)
	attrs = observed.Str(attrs, "task_role", taskRole)
	attrs = observed.Str(attrs, "execution_role", execRole)
	attrs = observed.List(attrs, "secrets", uniq(secretNames))
	return attrs
}

// roleName returns the name part of an IAM role ARN.
func roleName(arn string) string {
	if arn == "" {
		return ""
	}
	return arn[strings.LastIndex(arn, "/")+1:]
}

// secretsManagerSuffixLen is the "-AbCdEf" AWS adds to secret ARNs.
const secretsManagerSuffixLen = 7

// SecretName turns a secret reference into a name: Secrets Manager ARNs lose
// the random suffix and any JSON key, SSM parameter ARNs become the path.
func SecretName(valueFrom string) string {
	switch {
	case strings.Contains(valueFrom, ":secretsmanager:"):
		parts := strings.Split(valueFrom, ":")
		if len(parts) < 7 {
			return valueFrom
		}
		name := parts[6]
		if len(name) > secretsManagerSuffixLen && name[len(name)-secretsManagerSuffixLen] == '-' {
			name = name[:len(name)-secretsManagerSuffixLen]
		}
		return name
	case strings.Contains(valueFrom, ":ssm:"):
		if i := strings.Index(valueFrom, ":parameter"); i >= 0 {
			name := valueFrom[i+len(":parameter"):]
			if !strings.HasPrefix(name, "/") {
				name = "/" + name
			}
			return name
		}
	}
	return valueFrom
}

func (c *collector) loadBalancers(ctx context.Context, region string, api ELBv2API) {
	var lbs []elbtypes.LoadBalancer
	var marker *string
	for {
		out, err := api.DescribeLoadBalancers(ctx, &elbv2.DescribeLoadBalancersInput{Marker: marker})
		if err != nil {
			c.warn(region+" load balancers", err)
			return
		}
		lbs = append(lbs, out.LoadBalancers...)
		if marker = out.NextMarker; marker == nil {
			break
		}
	}
	for _, lb := range lbs {
		arn := aws.ToString(lb.LoadBalancerArn)
		var subnets []string
		for _, az := range lb.AvailabilityZones {
			subnets = append(subnets, aws.ToString(az.SubnetId))
		}
		c.useSGs(arn, lb.SecurityGroups)
		if dns := normalizeDNS(aws.ToString(lb.DNSName)); dns != "" {
			c.lbByDNS[dns] = arn
			c.host(dns, arn)
		}
		var attrs []observed.Attr
		attrs = observed.Str(attrs, lang.AttrTitle, aws.ToString(lb.LoadBalancerName))
		attrs = observed.Str(attrs, lang.AttrVPC, aws.ToString(lb.VpcId))
		attrs = observed.Str(attrs, "scheme", string(lb.Scheme))
		attrs = observed.Str(attrs, "dns_name", aws.ToString(lb.DNSName))
		attrs = observed.List(attrs, lang.AttrSubnets, uniq(subnets))
		attrs = observed.List(attrs, lang.AttrSGs, lb.SecurityGroups)
		c.add(region, observed.Block{Kind: lang.KindLoadBalancer, Label: arn, Attrs: attrs, Nested: c.listeners(ctx, region, api, arn)})
	}
	c.accessLogBuckets(ctx, region, api, lbs)
}

// Load balancer attributes that name the access log bucket.
const (
	attrAccessLogsEnabled = "access_logs.s3.enabled"
	attrAccessLogsBucket  = "access_logs.s3.bucket"
	attrTrue              = "true"
	// evidenceAccessLogs is constant: the bucket name never reaches the file.
	evidenceAccessLogs = "ALB access log bucket"
)

// accessLogBuckets links a load balancer to the existing bucket it writes
// access logs to. It needs the optional ELBv2AttributesAPI. A denial skips the
// rest with one warning.
func (c *collector) accessLogBuckets(ctx context.Context, region string, api ELBv2API, lbs []elbtypes.LoadBalancer) {
	attributes, ok := api.(ELBv2AttributesAPI)
	if !ok {
		return
	}
	for _, lb := range lbs {
		if lb.Type == elbtypes.LoadBalancerTypeEnumGateway {
			continue
		}
		arn := aws.ToString(lb.LoadBalancerArn)
		out, err := attributes.DescribeLoadBalancerAttributes(ctx, &elbv2.DescribeLoadBalancerAttributesInput{LoadBalancerArn: aws.String(arn)})
		if err != nil {
			c.warn(region+" load balancer access log buckets skipped", err)
			return
		}
		enabled, bucket := false, ""
		for _, a := range out.Attributes {
			switch aws.ToString(a.Key) {
			case attrAccessLogsEnabled:
				enabled = aws.ToString(a.Value) == attrTrue
			case attrAccessLogsBucket:
				bucket = aws.ToString(a.Value)
			}
		}
		if enabled && validBucketName(bucket) {
			c.pend(arn, "arn:"+c.partition+":s3:::"+bucket, kindS3, viaOrigin, evidenceAccessLogs)
		}
	}
}

func (c *collector) listeners(ctx context.Context, region string, api ELBv2API, lbARN string) []observed.Nested {
	var out []observed.Nested
	var marker *string
	for {
		ls, err := api.DescribeListeners(ctx, &elbv2.DescribeListenersInput{LoadBalancerArn: aws.String(lbARN), Marker: marker})
		if err != nil {
			c.warn(region+" listeners of "+shortID(lbARN), err)
			return out
		}
		for _, l := range ls.Listeners {
			var attrs []observed.Attr
			attrs = observed.Num(attrs, "port", int64(aws.ToInt32(l.Port)))
			attrs = observed.Str(attrs, "protocol", string(l.Protocol))
			rules := c.rules(ctx, region, api, lbARN, aws.ToString(l.ListenerArn), aws.ToInt32(l.Port))
			out = append(out, observed.Nested{Type: "listener", Attrs: attrs, Nested: rules})
		}
		if marker = ls.NextMarker; marker == nil {
			return out
		}
	}
}

func (c *collector) rules(ctx context.Context, region string, api ELBv2API, lbARN, listenerARN string, port int32) []observed.Nested {
	var out []observed.Nested
	var marker *string
	var all []elbtypes.Rule
	for {
		rs, err := api.DescribeRules(ctx, &elbv2.DescribeRulesInput{ListenerArn: aws.String(listenerARN), Marker: marker})
		if err != nil {
			c.warn(region+" rules of "+shortID(listenerARN), err)
			return out
		}
		all = append(all, rs.Rules...)
		if marker = rs.NextMarker; marker == nil {
			break
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return rulePriority(all[i]) < rulePriority(all[j]) })
	for _, r := range all {
		var hosts, paths []string
		for _, cond := range r.Conditions {
			switch aws.ToString(cond.Field) {
			case "host-header":
				if cond.HostHeaderConfig != nil {
					hosts = append(hosts, cond.HostHeaderConfig.Values...)
				}
				hosts = append(hosts, cond.Values...)
			case "path-pattern":
				if cond.PathPatternConfig != nil {
					paths = append(paths, cond.PathPatternConfig.Values...)
				}
				paths = append(paths, cond.Values...)
			}
		}
		var attrs []observed.Attr
		attrs = observed.Str(attrs, "host", strings.Join(uniq(hosts), ","))
		attrs = observed.Str(attrs, "path", strings.Join(uniq(paths), ","))
		if p := rulePriority(r); p < defaultRulePriority {
			attrs = observed.Num(attrs, "priority", int64(p))
		}
		for _, tg := range forwardTargets(r.Actions) {
			if svc, ok := c.serviceByTargetGroup[tg]; ok {
				attrs = observed.Str(attrs, "forward", svc)
				evidence := fmt.Sprintf("listener %d", port)
				if len(hosts) > 0 {
					evidence += ", host " + strings.Join(uniq(hosts), ",")
				}
				if len(paths) > 0 {
					evidence += ", path " + strings.Join(uniq(paths), ",")
				}
				c.albForwards[lbARN] = append(c.albForwards[lbARN], albForward{Service: svc, Evidence: evidence})
				break
			}
		}
		if len(attrs) == 0 {
			continue // the default rule with a fixed response says nothing about the map
		}
		out = append(out, observed.Nested{Type: "rule", Attrs: attrs})
	}
	return out
}

// defaultRulePriority sorts the default rule after numbered ones.
const defaultRulePriority = 1 << 30

func rulePriority(r elbtypes.Rule) int {
	var p int
	if _, err := fmt.Sscan(aws.ToString(r.Priority), &p); err != nil {
		return defaultRulePriority
	}
	return p
}

func forwardTargets(actions []elbtypes.Action) []string {
	var out []string
	for _, a := range actions {
		if a.Type != elbtypes.ActionTypeEnumForward {
			continue
		}
		if tg := aws.ToString(a.TargetGroupArn); tg != "" {
			out = append(out, tg)
		}
		if a.ForwardConfig != nil {
			for _, t := range a.ForwardConfig.TargetGroups {
				out = append(out, aws.ToString(t.TargetGroupArn))
			}
		}
	}
	return uniq(out)
}

func normalizeDNS(name string) string {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	return strings.TrimPrefix(name, "dualstack.")
}
