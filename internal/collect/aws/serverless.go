package aws

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
)

// Lambda, API Gateway and CloudFront: read in depth because their
// configuration says where they run and what they call.

const (
	platformLambda = "aws-lambda"
	typeRESTAPI    = "apigateway:restapis"
	typeHTTPAPI    = "apigateway:apis"
	typeCDN        = "cloudfront:distribution"
	// integrationEvidenceLimit keeps a long API's evidence readable.
	integrationEvidenceLimit = 4
)

func (c *collector) lambdas(ctx context.Context, region string, api LambdaAPI) {
	var marker *string
	for {
		out, err := api.ListFunctions(ctx, &lambda.ListFunctionsInput{Marker: marker})
		if err != nil {
			c.warn(region+" Lambda functions", err)
			return
		}
		for _, f := range out.Functions {
			arn, name := aws.ToString(f.FunctionArn), aws.ToString(f.FunctionName)
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, name)
			var subnets, sgs []string
			if vc := f.VpcConfig; vc != nil && aws.ToString(vc.VpcId) != "" {
				attrs = observed.Str(attrs, lang.AttrVPC, aws.ToString(vc.VpcId))
				subnets, sgs = vc.SubnetIds, vc.SecurityGroupIds
				c.useSGs(arn, sgs)
			} else {
				attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			}
			attrs = observed.Str(attrs, "platform", platformLambda)
			attrs = observed.Str(attrs, "runtime", string(f.Runtime))
			if role := roleName(aws.ToString(f.Role)); role != "" {
				attrs = observed.Str(attrs, "task_role", role)
				c.usedRoles[role] = true
			}
			attrs = observed.List(attrs, lang.AttrSubnets, subnets)
			attrs = observed.List(attrs, lang.AttrSGs, sgs)
			c.add(region, observed.Block{Kind: lang.KindFunction, Label: arn, Attrs: attrs})
			if f.Environment == nil {
				cfg, err := api.GetFunctionConfiguration(ctx, &lambda.GetFunctionConfigurationInput{FunctionName: f.FunctionArn})
				if err != nil {
					c.warn(region+" Lambda configuration "+name, err)
				} else {
					f.Environment = cfg.Environment
				}
			}
			if f.Environment != nil {
				for _, k := range sortedKeys(f.Environment.Variables) {
					c.env = append(c.env, envVar{owner: arn, name: k, value: f.Environment.Variables[k], where: "Lambda " + name})
				}
			}
		}
		if marker = out.NextMarker; marker == nil {
			break
		}
	}
	c.triggers(ctx, region, api)
}

// triggers links each event source (a queue, a stream) to its function.
func (c *collector) triggers(ctx context.Context, region string, api LambdaAPI) {
	var marker *string
	for {
		out, err := api.ListEventSourceMappings(ctx, &lambda.ListEventSourceMappingsInput{Marker: marker})
		if err != nil {
			c.warn(region+" Lambda event source mappings", err)
			return
		}
		for _, m := range out.EventSourceMappings {
			src, fn := aws.ToString(m.EventSourceArn), unqualified(aws.ToString(m.FunctionArn))
			if src == "" || fn == "" {
				continue
			}
			evidence := "event source mapping"
			if s := aws.ToString(m.State); s != "" {
				evidence += " (" + strings.ToLower(s) + ")"
			}
			// The pending link points from the source to the function: the
			// function is known, the source is resolved later (it may be a
			// queue only the inventory lists).
			c.pendFrom(src, fn, viaTrigger, evidence)
		}
		if marker = out.NextMarker; marker == nil {
			return
		}
	}
}

// pendFrom is a pending link whose source is the unresolved side.
func (c *collector) pendFrom(source, to, via, evidence string) {
	c.pendingFrom = append(c.pendingFrom, pendingLink{from: source, target: to, via: via, evidence: evidence})
}

func (c *collector) restAPIs(ctx context.Context, region string, api APIGatewayAPI) {
	var pos *string
	for {
		out, err := api.GetRestApis(ctx, &apigateway.GetRestApisInput{Position: pos})
		if err != nil {
			c.warn(region+" API Gateway REST APIs", err)
			return
		}
		for _, a := range out.Items {
			id := aws.ToString(a.Id)
			label := fmt.Sprintf("arn:aws:apigateway:%s::/restapis/%s", region, id)
			c.add(region, observed.Block{Kind: lang.KindResource, Label: label, Attrs: c.apiAttrs(aws.ToString(a.Name), typeRESTAPI, region)})
			c.host(fmt.Sprintf("%s.execute-api.%s.amazonaws.com", id, region), label)
			c.restIntegrations(ctx, region, api, id, label)
		}
		if pos = out.Position; aws.ToString(pos) == "" {
			return
		}
	}
}

func (c *collector) restIntegrations(ctx context.Context, region string, api APIGatewayAPI, id, label string) {
	routes := map[string][]string{} // integration URI -> "GET /path"
	var pos *string
	for {
		out, err := api.GetResources(ctx, &apigateway.GetResourcesInput{RestApiId: aws.String(id), Embed: []string{"methods"}, Position: pos})
		if err != nil {
			c.warn(region+" API Gateway resources of "+id, err)
			break
		}
		for _, r := range out.Items {
			for _, verb := range sortedKeys(r.ResourceMethods) {
				m := r.ResourceMethods[verb]
				if m.MethodIntegration == nil || aws.ToString(m.MethodIntegration.Uri) == "" {
					continue
				}
				uri := aws.ToString(m.MethodIntegration.Uri)
				routes[uri] = append(routes[uri], verb+" "+aws.ToString(r.Path))
			}
		}
		if pos = out.Position; aws.ToString(pos) == "" {
			break
		}
	}
	for _, uri := range sortedKeys(routes) {
		c.pend(label, uri, "http", viaIntegration, routeEvidence(routes[uri]))
	}
}

func routeEvidence(routes []string) string {
	sort.Strings(routes)
	if len(routes) > integrationEvidenceLimit {
		return fmt.Sprintf("%s and %d more", strings.Join(routes[:integrationEvidenceLimit], ", "), len(routes)-integrationEvidenceLimit)
	}
	return strings.Join(routes, ", ")
}

func (c *collector) httpAPIs(ctx context.Context, region string, api APIGatewayV2API) {
	var token *string
	for {
		out, err := api.GetApis(ctx, &apigatewayv2.GetApisInput{NextToken: token})
		if err != nil {
			c.warn(region+" API Gateway HTTP APIs", err)
			return
		}
		for _, a := range out.Items {
			id := aws.ToString(a.ApiId)
			label := fmt.Sprintf("arn:aws:apigateway:%s::/apis/%s", region, id)
			c.add(region, observed.Block{Kind: lang.KindResource, Label: label, Attrs: c.apiAttrs(aws.ToString(a.Name), typeHTTPAPI, region)})
			c.host(hostOf(aws.ToString(a.ApiEndpoint)), label)
			c.httpIntegrations(ctx, region, api, id, label)
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

func (c *collector) httpIntegrations(ctx context.Context, region string, api APIGatewayV2API, id, label string) {
	var token *string
	for {
		out, err := api.GetIntegrations(ctx, &apigatewayv2.GetIntegrationsInput{ApiId: aws.String(id), NextToken: token})
		if err != nil {
			c.warn(region+" API Gateway integrations of "+id, err)
			return
		}
		for _, in := range out.Items {
			if uri := aws.ToString(in.IntegrationUri); uri != "" {
				c.pend(label, uri, "http", viaIntegration, "integration "+strings.ToLower(string(in.IntegrationType)))
			}
		}
		if token = out.NextToken; token == nil {
			return
		}
	}
}

func (c *collector) apiAttrs(name, typ, region string) []observed.Attr {
	var attrs []observed.Attr
	attrs = observed.Str(attrs, lang.AttrTitle, name)
	attrs = observed.Str(attrs, lang.AttrAccount, c.account)
	attrs = observed.Str(attrs, "type", typ)
	attrs = observed.Str(attrs, "region", region)
	return attrs
}

// distributions reads CloudFront: each distribution and the origins it
// serves from (load balancers, buckets, APIs).
func (c *collector) distributions(ctx context.Context, api CloudFrontAPI) {
	if api == nil {
		return
	}
	var marker *string
	for {
		out, err := api.ListDistributions(ctx, &cloudfront.ListDistributionsInput{Marker: marker})
		if err != nil {
			c.warn("CloudFront distributions", err)
			return
		}
		list := out.DistributionList
		if list == nil {
			return
		}
		for _, d := range list.Items {
			arn := aws.ToString(d.ARN)
			title := aws.ToString(d.Comment)
			if d.Aliases != nil && len(d.Aliases.Items) > 0 {
				title = d.Aliases.Items[0]
			}
			if title == "" {
				title = aws.ToString(d.Id)
			}
			var attrs []observed.Attr
			attrs = observed.Str(attrs, lang.AttrTitle, title)
			attrs = observed.Str(attrs, lang.AttrAccount, c.account)
			attrs = observed.Str(attrs, "type", typeCDN)
			attrs = observed.Str(attrs, "status", strings.ToLower(aws.ToString(d.Status)))
			c.add(global, observed.Block{Kind: lang.KindResource, Label: arn, Attrs: attrs})
			c.host(aws.ToString(d.DomainName), arn)
			if d.Origins != nil {
				for _, o := range d.Origins.Items {
					c.pend(arn, aws.ToString(o.DomainName), "", viaOrigin, "origin "+aws.ToString(o.Id))
				}
			}
		}
		if !aws.ToBool(list.IsTruncated) {
			return
		}
		marker = list.NextMarker
	}
}
