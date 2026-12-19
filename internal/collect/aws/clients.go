package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/resourceexplorer2"
	"github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// sessionName shows up in CloudTrail when sync assumes a role.
const sessionName = "infrawalk-sync"

// Options says how to get credentials. With Profile empty and RoleARN empty
// the SDK's default chain is used, which covers GitHub Actions OIDC
// (AWS_ROLE_ARN + AWS_WEB_IDENTITY_TOKEN_FILE) and env credentials set by
// aws-actions/configure-aws-credentials.
type Options struct {
	Profile string
	RoleARN string
	Regions []string
}

// NewClients builds read-only clients for every region in o.
func NewClients(ctx context.Context, o Options) (Clients, error) {
	if len(o.Regions) == 0 {
		return Clients{}, fmt.Errorf("no regions to sync")
	}
	var loadOpts []func(*config.LoadOptions) error
	if o.Profile != "" {
		loadOpts = append(loadOpts, config.WithSharedConfigProfile(o.Profile))
	}
	loadOpts = append(loadOpts, config.WithRegion(o.Regions[0]))
	cfg, err := config.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return Clients{}, fmt.Errorf("loading AWS configuration: %w", err)
	}
	if o.RoleARN != "" {
		provider := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), o.RoleARN, func(a *stscreds.AssumeRoleOptions) {
			a.RoleSessionName = sessionName
		})
		cfg.Credentials = aws.NewCredentialsCache(provider)
	}

	regional := func(r string) aws.Config {
		c := cfg.Copy()
		c.Region = r
		return c
	}
	out := Clients{
		STS:     sts.NewFromConfig(cfg),
		IAM:     iam.NewFromConfig(cfg),
		Route53: route53.NewFromConfig(cfg),
		S3:      s3.NewFromConfig(cfg),
		// CloudFront is global; its API lives in us-east-1.
		CloudFront: cloudfront.NewFromConfig(regional("us-east-1")),
		S3ForRegion: func(r string) S3API {
			return s3.NewFromConfig(regional(r))
		},
	}
	for _, r := range o.Regions {
		rc := regional(r)
		out.Regions = append(out.Regions, RegionalClients{
			Region: r,
			Queues: sqs.NewFromConfig(rc), Tables: dynamodb.NewFromConfig(rc),
			EC2:          ec2.NewFromConfig(rc),
			ECS:          ecs.NewFromConfig(rc),
			ELBv2:        elbv2.NewFromConfig(rc),
			RDS:          rds.NewFromConfig(rc),
			ElastiCache:  elasticache.NewFromConfig(rc),
			Lambda:       lambda.NewFromConfig(rc),
			APIGateway:   apigateway.NewFromConfig(rc),
			APIGatewayV2: apigatewayv2.NewFromConfig(rc),
			Explorer:     resourceexplorer2.NewFromConfig(rc),
			Tagging:      resourcegroupstaggingapi.NewFromConfig(rc),
		})
	}
	return out, nil
}
