package aws

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	r53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

const global = observed.GlobalScope

// listBucketsPage is any valid MaxBuckets: passing one makes S3 return each
// bucket's region.
const listBucketsPage = 1000

// noPublicAccessBlock is the error S3 returns when a bucket has no setting.
const noPublicAccessBlock = "NoSuchPublicAccessBlockConfiguration"

// dnsTypes are the record types sync keeps. TXT, MX and the like are left out
// (TXT records often hold verification tokens).
var dnsTypes = map[r53types.RRType]bool{r53types.RRTypeA: true, r53types.RRTypeAaaa: true, r53types.RRTypeCname: true}

func (c *collector) accountBlock(ctx context.Context, api IAMAPI, regions []string) {
	var alias string
	if api != nil {
		out, err := api.ListAccountAliases(ctx, &iam.ListAccountAliasesInput{})
		if err != nil {
			c.warn("account alias", err)
		} else if len(out.AccountAliases) > 0 {
			alias = out.AccountAliases[0]
		}
	}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, alias)
	attrs = observed.Str(attrs, "alias", alias)
	attrs = observed.List(attrs, lang.AttrRegions, regions)
	c.add(global, observed.Block{Kind: lang.KindAccount, Label: c.account, Attrs: attrs})
}

func (c *collector) buckets(ctx context.Context, api S3API, forRegion func(string) S3API, regions []string) {
	if api == nil {
		return
	}
	var token *string
	for {
		out, err := api.ListBuckets(ctx, &s3.ListBucketsInput{MaxBuckets: aws.Int32(listBucketsPage), ContinuationToken: token})
		if err != nil {
			c.warn("S3 buckets", err)
			return
		}
		for _, b := range out.Buckets {
			name, region := aws.ToString(b.Name), aws.ToString(b.BucketRegion)
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, name)
			attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			attrs = observed.Str(attrs, "region", region)
			if forRegion != nil && region != "" {
				if blocked, ok := c.publicAccessBlocked(ctx, forRegion(region), name); ok {
					attrs = observed.Bool(attrs, "public_access_blocked", blocked)
				}
			}
			arn := "arn:aws:s3:::" + name
			c.add(global, observed.Block{Kind: lang.KindBucket, Label: arn, Attrs: attrs})
			c.host(name+".s3.amazonaws.com", arn)
			if region != "" {
				c.host(name+".s3."+region+".amazonaws.com", arn)
			}
		}
		if token = out.ContinuationToken; token == nil {
			return
		}
	}
}

// publicAccessBlocked reports whether all four public access settings are on.
func (c *collector) publicAccessBlocked(ctx context.Context, api S3API, bucket string) (bool, bool) {
	out, err := api.GetPublicAccessBlock(ctx, &s3.GetPublicAccessBlockInput{Bucket: aws.String(bucket)})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == noPublicAccessBlock {
			return false, true
		}
		c.warn("S3 public access block of "+bucket, err)
		return false, false
	}
	p := out.PublicAccessBlockConfiguration
	if p == nil {
		return false, true
	}
	return aws.ToBool(p.BlockPublicAcls) && aws.ToBool(p.BlockPublicPolicy) && aws.ToBool(p.IgnorePublicAcls) && aws.ToBool(p.RestrictPublicBuckets), true
}

func (c *collector) dns(ctx context.Context, api Route53API) {
	if api == nil {
		return
	}
	var marker *string
	for {
		out, err := api.ListHostedZones(ctx, &route53.ListHostedZonesInput{Marker: marker})
		if err != nil {
			c.warn("Route 53 hosted zones", err)
			return
		}
		for _, z := range out.HostedZones {
			c.records(ctx, api, z)
		}
		if !out.IsTruncated {
			return
		}
		marker = out.NextMarker
	}
}

func (c *collector) records(ctx context.Context, api Route53API, z r53types.HostedZone) {
	zoneID := strings.TrimPrefix(aws.ToString(z.Id), "/hostedzone/")
	in := &route53.ListResourceRecordSetsInput{HostedZoneId: z.Id}
	for {
		out, err := api.ListResourceRecordSets(ctx, in)
		if err != nil {
			c.warn("Route 53 records of "+aws.ToString(z.Name), err)
			return
		}
		for _, r := range out.ResourceRecordSets {
			if !dnsTypes[r.Type] {
				continue
			}
			name := strings.ReplaceAll(aws.ToString(r.Name), `\052`, "*")
			label := zoneID + "/" + name + "/" + string(r.Type)
			if sid := aws.ToString(r.SetIdentifier); sid != "" {
				label += "/" + sid
			}
			var target string
			var values []string
			if r.AliasTarget != nil {
				target = aws.ToString(r.AliasTarget.DNSName)
				values = []string{target}
			}
			for _, rr := range r.ResourceRecords {
				values = append(values, aws.ToString(rr.Value))
				if r.Type == r53types.RRTypeCname {
					target = aws.ToString(rr.Value)
				}
			}
			c.short[label] = strings.TrimSuffix(name, ".")
			var attrs []observed.Attr
			// The record name is its title: a map full of "A" and "CNAME"
			// labels says nothing.
			attrs = observed.Str(attrs, lang.AttrTitle, strings.TrimSuffix(name, "."))
			attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			attrs = observed.Str(attrs, "zone", aws.ToString(z.Name))
			attrs = observed.Str(attrs, "record", name)
			attrs = observed.Str(attrs, "type", string(r.Type))
			if lb := c.hosts[normalizeDNS(target)]; lb != "" {
				c.host(name, lb)
				attrs = observed.Str(attrs, "points_to", lb)
				c.connection(global, label, lb, "dns", "dns", name+" → "+normalizeDNS(target))
			} else {
				attrs = observed.Str(attrs, "value", strings.Join(values, ","))
			}
			c.add(global, observed.Block{Kind: lang.KindDNSRecord, Label: label, Attrs: attrs})
		}
		if !out.IsTruncated {
			return
		}
		in.StartRecordName, in.StartRecordType, in.StartRecordIdentifier = out.NextRecordName, out.NextRecordType, out.NextRecordIdentifier
	}
}

// roles keeps roles that services use and roles that an OIDC provider (such
// as GitHub Actions) can assume. Policies are never read.
func (c *collector) roles(ctx context.Context, api IAMAPI) {
	if api == nil {
		return
	}
	var marker *string
	for {
		out, err := api.ListRoles(ctx, &iam.ListRolesInput{Marker: marker})
		if err != nil {
			c.warn("IAM roles", err)
			return
		}
		for _, r := range out.Roles {
			name := aws.ToString(r.RoleName)
			trusted, federated := trustedBy(aws.ToString(r.AssumeRolePolicyDocument))
			if !c.usedRoles[name] && !federated {
				continue
			}
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, name)
			attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			attrs = observed.List(attrs, "trusted_by", trusted)
			c.add(global, observed.Block{Kind: lang.KindRole, Label: aws.ToString(r.Arn), Attrs: attrs})
		}
		if !out.IsTruncated {
			return
		}
		marker = out.Marker
	}
}

// trustedBy lists the service and OIDC principals of a trust policy, and
// whether any principal is an OIDC provider.
func trustedBy(doc string) ([]string, bool) {
	if decoded, err := url.QueryUnescape(doc); err == nil {
		doc = decoded
	}
	var policy struct {
		Statement []struct {
			Principal json.RawMessage
		}
	}
	if json.Unmarshal([]byte(doc), &policy) != nil {
		return nil, false
	}
	var out []string
	federated := false
	for _, st := range policy.Statement {
		var p map[string]json.RawMessage
		if json.Unmarshal(st.Principal, &p) != nil {
			continue
		}
		for _, s := range stringOrList(p["Service"]) {
			out = append(out, s)
		}
		for _, f := range stringOrList(p["Federated"]) {
			federated = true
			if i := strings.Index(f, "oidc-provider/"); i >= 0 {
				f = f[i+len("oidc-provider/"):]
			}
			out = append(out, f)
		}
	}
	out = uniq(out)
	sort.Strings(out)
	return out, federated
}

func stringOrList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(raw, &many)
	return many
}
