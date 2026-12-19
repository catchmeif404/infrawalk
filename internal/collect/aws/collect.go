package aws

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// Result is what one Collect run found.
type Result struct {
	Account string
	Files   []observed.File
	// Warnings are parts that could not be read (often AccessDenied); the
	// rest of the account is still written.
	Warnings []string
}

// collector keeps lookup tables that connection inference needs.
type collector struct {
	account, partition string
	warnings           []string

	// blocks by scope (region or observed.GlobalScope)
	blocks map[string][]observed.Block

	kindOf map[string]lang.Kind // AWS ID -> kind
	// sgUsers: security group ID -> resources that use it.
	sgUsers map[string][]string
	// sgRules: security group ID -> inbound rules.
	sgRules map[string][]sgRule
	// sgOf: resource ID -> its security groups, in order.
	sgOf map[string][]string
	// natByIP: NAT public IP -> NAT gateway ID.
	natByIP map[string]string
	// serviceByTargetGroup: target group ARN -> ECS service ARN.
	serviceByTargetGroup map[string]string
	// lbByDNS: load balancer DNS name (lower case, no trailing dot) -> ARN.
	lbByDNS map[string]string
	// regionOf: resource ID -> region of its block.
	regionOf map[string]string
	// roles referenced by services, by role name.
	usedRoles map[string]bool
	// albForwards: load balancer ARN -> service ARNs its rules forward to.
	albForwards map[string][]albForward
	// connections by scope
	conns     map[string][]observed.Block
	connNames map[string]int
	// short: AWS ID -> readable name for connection labels.
	short map[string]string

	// hosts: host name -> resource it reaches (load balancers, databases,
	// caches, buckets, distributions, APIs).
	hosts     map[string]string
	managedDB map[string]string // RDS-managed secret ARN -> DB ARN
	// names: queue, table, bucket and function names and queue URLs -> ID.
	names map[string]string
	// pending links found while reading, resolved by resolveLinks.
	pending, pendingFrom []pendingLink
	// env holds environment variables in memory only, for matching.
	env []envVar
	// pairs: "from\x00to" -> the connection block already written.
	pairs map[string]linkRef
}

type sgRule struct {
	Protocol, Ports, FromSG, CIDR string
}

type albForward struct {
	Service, Evidence string
}

// Collect reads the account behind c. Nothing in it writes to AWS.
func Collect(ctx context.Context, c Clients) (Result, error) {
	id, err := c.STS.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return Result{}, fmt.Errorf("cannot tell which account the credentials belong to: %w", err)
	}
	col := &collector{
		account: aws.ToString(id.Account),
		blocks:  map[string][]observed.Block{}, kindOf: map[string]lang.Kind{},
		sgUsers: map[string][]string{}, sgRules: map[string][]sgRule{}, sgOf: map[string][]string{},
		natByIP: map[string]string{}, serviceByTargetGroup: map[string]string{}, lbByDNS: map[string]string{},
		regionOf: map[string]string{}, usedRoles: map[string]bool{}, albForwards: map[string][]albForward{},
		conns: map[string][]observed.Block{}, connNames: map[string]int{}, short: map[string]string{},
		managedDB: map[string]string{}, hosts: map[string]string{}, names: map[string]string{}, pairs: map[string]linkRef{},
	}

	col.partition = "aws"
	if parts := strings.Split(aws.ToString(id.Arn), ":"); len(parts) >= 2 && parts[0] == "arn" {
		col.partition = parts[1]
	}
	var regions []string
	for _, rc := range c.Regions {
		regions = append(regions, rc.Region)
		col.region(ctx, rc)
	}
	col.accountBlock(ctx, c.IAM, regions)
	col.buckets(ctx, c.S3, c.S3ForRegion, regions)
	col.distributions(ctx, c.CloudFront)
	col.dns(ctx, c.Route53)
	col.roles(ctx, c.IAM)
	col.inventory(ctx, c.Regions)
	col.inferLoadBalancers()
	if err := col.workflows(c.WorkflowDirs); err != nil {
		return Result{}, err
	}
	col.resolveLinks()
	// Configuration evidence wins. A firewall rule can corroborate a
	// dependency, but cannot establish the application protocol.
	col.inferSecurityGroups()

	res := Result{Account: col.account, Warnings: col.warnings}
	scopes := append([]string{observed.GlobalScope}, regions...)
	for _, scope := range scopes {
		blocks := append(col.blocks[scope], col.conns[scope]...)
		res.Files = append(res.Files, observed.File{Account: col.account, Scope: scope, Blocks: blocks})
	}
	return res, nil
}

func (c *collector) add(scope string, b observed.Block) {
	c.blocks[scope] = append(c.blocks[scope], b)
	c.kindOf[b.Label] = b.Kind
	c.regionOf[b.Label] = scope
	for _, a := range b.Attrs {
		if a.Name == lang.AttrTitle {
			c.short[b.Label] = a.Value.AsString()
		}
	}
}

// name is the readable name of id for connection labels.
func (c *collector) name(id string) string {
	if n, ok := c.short[id]; ok {
		return n
	}
	return shortID(id)
}

// warn records a part that could not be read, without failing the sync.
func (c *collector) warn(what string, err error) {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		c.warnings = append(c.warnings, fmt.Sprintf("%s: %s (%s)", what, apiErr.ErrorCode(), apiErr.ErrorMessage()))
		return
	}
	c.warnings = append(c.warnings, fmt.Sprintf("%s: %v", what, err))
}

func (c *collector) region(ctx context.Context, rc RegionalClients) {
	r := rc.Region
	if rc.EC2 != nil {
		c.network(ctx, r, rc.EC2)
		c.instances(ctx, r, rc.EC2)
	}
	if rc.ECS != nil {
		c.containers(ctx, r, rc.ECS)
	}
	if rc.ELBv2 != nil {
		c.loadBalancers(ctx, r, rc.ELBv2)
	}
	if rc.RDS != nil {
		c.databases(ctx, r, rc.RDS)
	}
	if rc.ElastiCache != nil {
		c.caches(ctx, r, rc.ElastiCache)
	}
	if rc.Lambda != nil {
		c.lambdas(ctx, r, rc.Lambda)
	}
	if rc.APIGateway != nil {
		c.restAPIs(ctx, r, rc.APIGateway)
	}
	if rc.APIGatewayV2 != nil {
		c.httpAPIs(ctx, r, rc.APIGatewayV2)
	}
}

// useSGs records that resource id uses these security groups.
func (c *collector) useSGs(id string, sgs []string) {
	c.sgOf[id] = sgs
	for _, sg := range sgs {
		c.sgUsers[sg] = append(c.sgUsers[sg], id)
	}
}

// connection adds an inferred connection with a short, unique label.
func (c *collector) connection(scope string, from, to string, kind string, via string, evidence string) {
	pair := from + "\x00" + to
	if ref, ok := c.pairs[pair]; ok {
		c.addEvidence(ref, evidence)
		return
	}
	base := fmt.Sprintf("%s/%s->%s", via, c.name(from), c.name(to))
	c.connNames[base]++
	label := base
	if n := c.connNames[base]; n > 1 {
		label = fmt.Sprintf("%s#%d", base, n)
	}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrFrom, from)
	attrs = observed.Str(attrs, lang.AttrTo, to)
	attrs = observed.Str(attrs, lang.AttrKind, kind)
	attrs = observed.Str(attrs, lang.AttrVia, via)
	attrs = observed.Str(attrs, "evidence", evidence)
	c.conns[scope] = append(c.conns[scope], observed.Block{Kind: lang.KindConnection, Label: label, Attrs: attrs})
	c.pairs[pair] = linkRef{scope: scope, index: len(c.conns[scope]) - 1}
}

// shortID is the readable tail of an ARN or ID: service/core/api -> api.
func shortID(id string) string {
	if i := strings.LastIndexAny(id, "/:"); i >= 0 && i < len(id)-1 {
		return id[i+1:]
	}
	return id
}

// nameTag returns the Name tag, the only tag sync keeps.
func nameTag[T any](tags []T, key func(T) (string, string)) string {
	for _, t := range tags {
		if k, v := key(t); k == "Name" {
			return v
		}
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func uniq(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range items {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
