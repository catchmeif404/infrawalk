package aws

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// Resource Groups Tagging API misses resources that have never been tagged.
// Merge the service listings by ARN with the metadata inventory.
func (c *collector) listDataStores(ctx context.Context, rc RegionalClients, found map[string]listed) {
	add := func(service, resource, kind string) {
		arn := fmt.Sprintf("arn:%s:%s:%s:%s:%s", c.partition, service, rc.Region, c.account, resource)
		found[arn] = listed{ARN: arn, Type: kind, Region: rc.Region}
	}
	if rc.Queues != nil {
		pages := sqs.NewListQueuesPaginator(rc.Queues, &sqs.ListQueuesInput{MaxResults: aws.Int32(1000)})
		for pages.HasMorePages() {
			out, err := pages.NextPage(ctx)
			if err != nil {
				c.warn(rc.Region+" SQS queues", err)
				break
			}
			for _, raw := range out.QueueUrls {
				u, err := url.Parse(raw)
				if err == nil && strings.HasPrefix(u.Path, "/"+c.account+"/") {
					add("sqs", path.Base(u.Path), "sqs:queue")
				}
			}
		}
	}
	if rc.Tables != nil {
		pages := dynamodb.NewListTablesPaginator(rc.Tables, &dynamodb.ListTablesInput{})
		for pages.HasMorePages() {
			out, err := pages.NextPage(ctx)
			if err != nil {
				c.warn(rc.Region+" DynamoDB tables", err)
				break
			}
			for _, name := range out.TableNames {
				add("dynamodb", "table/"+name, "dynamodb:table")
			}
		}
	}
}
