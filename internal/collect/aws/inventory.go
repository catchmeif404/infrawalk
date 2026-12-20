package aws

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	re2 "github.com/aws/aws-sdk-go-v2/service/resourceexplorer2"
	tagging "github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// The inventory lists every other resource in the account, so the map is not
// limited to the services sync reads in depth. It only knows each resource's
// ARN, type and region: where it sits and what it talks to is for people (or
// an AI through MCP) to write.
//
// It uses Resource Explorer when the region has a default view (every
// resource, tagged or not) and the Resource Groups Tagging API otherwise
// (only resources that have or had a tag).

const (
	inventoryPage = 100
	// arnParts: arn:partition:service:region:account:resource
	arnParts = 6
)

// deepTypes are read in depth by the other collectors.
var deepTypes = []string{
	"ec2:vpc", "ec2:subnet", "ec2:natgateway", "ec2:security-group",
	"ecs:cluster", "ecs:service",
	"elasticloadbalancing:loadbalancer",
	"rds:db", "rds:cluster",
	"elasticache:cluster", "elasticache:replicationgroup",
	"s3:bucket", "s3",
	"route53:hostedzone",
	"iam:role",
	// Lambda, CloudFront and API Gateway are read in depth too, but with the
	// same ARNs, so the inventory skips the ones already read (and still
	// lists them when the role cannot read them in depth).
}

// noiseTypes would crowd the map without telling how the system is built.
var noiseTypes = []string{
	"ec2:network-interface", "ec2:volume", "ec2:snapshot", "ec2:image", "ec2:route-table", "ec2:network-acl",
	"ec2:dhcp-options", "ec2:internet-gateway", "ec2:elastic-ip", "ec2:key-pair", "ec2:launch-template",
	"ec2:subnet-route-table-association", "ec2:security-group-rule", "ec2:vpc-flow-log",
	"ecs:task-definition", "ecs:task", "ecs:container-instance", "ecs:capacity-provider",
	"elasticloadbalancing:targetgroup", "elasticloadbalancing:listener", "elasticloadbalancing:listener-rule",
	"rds:snapshot", "rds:cluster-snapshot", "rds:pg", "rds:cluster-pg", "rds:subgrp", "rds:og",
	"elasticache:parametergroup", "elasticache:subnetgroup", "elasticache:snapshot", "elasticache:user",
	"elasticbeanstalk:configurationtemplate", "elasticbeanstalk:platform",
	"logs:log-group", "cloudwatch:alarm", "cloudwatch:dashboard", "backup:recovery-point",
	"iam", "kms", "ssm", "acm", "cloudtrail", "config", "events:rule", "tag", "resource-explorer-2",
}

// listed is one resource the inventory found.
type listed struct {
	ARN, Type, Region, Name string
}

func (c *collector) inventory(ctx context.Context, regions []RegionalClients) {
	configured := map[string]bool{}
	for _, rc := range regions {
		configured[rc.Region] = true
	}
	found := map[string]listed{}
	var taggedOnly []string
	for _, rc := range regions {
		c.listDataStores(ctx, rc, found)
		explored := false
		if rc.Explorer != nil {
			explored = c.explore(ctx, rc, found)
		}
		if !explored && rc.Tagging != nil {
			taggedOnly = append(taggedOnly, rc.Region)
			c.tagged(ctx, rc, found)
		}
	}
	if len(taggedOnly) > 0 {
		c.warnings = append(c.warnings, fmt.Sprintf(
			"untagged resources in %s: Resource Explorer default view unavailable; supplemental inventory uses tags. Direct service listings are unaffected",
			strings.Join(taggedOnly, ", ")))
	}

	for _, arn := range sortedKeys(found) {
		r := found[arn]
		if hasPrefix(r.Type, deepTypes) || hasPrefix(r.Type, noiseTypes) || c.kindOf[arn] != "" {
			continue
		}
		scope := r.Region
		if scope == "" || scope == "global" {
			scope = global
		} else if !configured[scope] {
			continue // an aggregator view also returns regions this source does not sync
		}
		kind, attrs := c.inventoryBlock(r)
		c.add(scope, observed.Block{Kind: kind, Label: arn, Attrs: attrs})
	}
}

// explore lists the region's default Resource Explorer view. It reports false
// when the region has none, so the caller falls back to the tagging API.
func (c *collector) explore(ctx context.Context, rc RegionalClients, found map[string]listed) bool {
	view, err := rc.Explorer.GetDefaultView(ctx, &re2.GetDefaultViewInput{})
	if err != nil || aws.ToString(view.ViewArn) == "" {
		return false
	}
	var token *string
	for {
		out, err := rc.Explorer.ListResources(ctx, &re2.ListResourcesInput{ViewArn: view.ViewArn, MaxResults: aws.Int32(inventoryPage), NextToken: token})
		if err != nil {
			c.warn("Resource Explorer resources in "+rc.Region, err)
			return true
		}
		for _, r := range out.Resources {
			arn := aws.ToString(r.Arn)
			if arn == "" {
				continue
			}
			arn = unqualified(arn)
			typ := aws.ToString(r.ResourceType)
			if typ == "" {
				typ = typeOfARN(arn)
			}
			found[arn] = listed{ARN: arn, Type: typ, Region: aws.ToString(r.Region), Name: found[arn].Name}
		}
		if token = out.NextToken; token == nil {
			return true
		}
	}
}

// tagged lists the resources of a region that have (or had) tags.
func (c *collector) tagged(ctx context.Context, rc RegionalClients, found map[string]listed) {
	var token *string
	for {
		out, err := rc.Tagging.GetResources(ctx, &tagging.GetResourcesInput{ResourcesPerPage: aws.Int32(inventoryPage), PaginationToken: token})
		if err != nil {
			c.warn("tagged resources in "+rc.Region, err)
			return
		}
		for _, m := range out.ResourceTagMappingList {
			arn := unqualified(aws.ToString(m.ResourceARN))
			if arn == "" {
				continue
			}
			name := ""
			for _, t := range m.Tags {
				if aws.ToString(t.Key) == "Name" {
					name = aws.ToString(t.Value)
				}
			}
			found[arn] = listed{ARN: arn, Type: typeOfARN(arn), Region: regionOfARN(arn), Name: name}
		}
		if token = out.PaginationToken; aws.ToString(token) == "" {
			return
		}
	}
}

// inventoryBlock picks the kind: Lambda, SQS and DynamoDB have kinds of their
// own; everything else is a resource with its type.
func (c *collector) inventoryBlock(r listed) (lang.Kind, []observed.Attr) {
	title := r.Name
	if title == "" {
		title = shortID(r.ARN)
	}
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, title)
	attrs = observed.Str(attrs, lang.AttrAccount, c.account)
	switch {
	case r.Type == "lambda:function":
		attrs = observed.Str(attrs, "platform", "aws-lambda")
		return lang.KindFunction, attrs
	case r.Type == "sqs:queue" || r.Type == "sqs":
		attrs = observed.Str(attrs, "platform", "sqs")
		return lang.KindQueue, attrs
	case r.Type == "dynamodb:table":
		attrs = observed.Str(attrs, "platform", "dynamodb")
		attrs = observed.Str(attrs, "engine", "dynamodb")
		return lang.KindDatabase, attrs
	}
	attrs = observed.Str(attrs, "type", r.Type)
	if r.Region != "" && r.Region != "global" {
		attrs = observed.Str(attrs, "region", r.Region)
	}
	return lang.KindResource, attrs
}

// typeOfARN is service:kind, like dynamodb:table, or just the service when
// the resource part has no kind (arn:aws:sqs:region:acct:name -> sqs).
func typeOfARN(arn string) string {
	p := strings.SplitN(arn, ":", arnParts)
	if len(p) < arnParts {
		return ""
	}
	service, res := p[2], p[5]
	if i := strings.IndexAny(res, "/:"); i > 0 {
		return service + ":" + res[:i]
	}
	return service
}

func regionOfARN(arn string) string {
	p := strings.SplitN(arn, ":", arnParts)
	if len(p) < arnParts {
		return ""
	}
	return p[3]
}

// unqualified drops a Lambda version or alias: ...:function:name:3 -> ...:function:name.
func unqualified(arn string) string {
	p := strings.Split(arn, ":")
	if len(p) == 8 && p[2] == "lambda" && p[5] == "function" {
		return strings.Join(p[:7], ":")
	}
	return arn
}

// hasPrefix reports whether typ is one of list or a sub-type of one
// ("elasticloadbalancing:loadbalancer/app" is in "elasticloadbalancing:loadbalancer").
func hasPrefix(typ string, list []string) bool {
	for _, t := range list {
		if typ == t || strings.HasPrefix(typ, t+":") || strings.HasPrefix(typ, t+"/") {
			return true
		}
	}
	return false
}
