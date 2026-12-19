package aws

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/catchmeif404/infrawalk/internal/lang"
)

type fakeStores struct{}

func (fakeStores) ListQueues(_ context.Context, in *sqs.ListQueuesInput, _ ...func(*sqs.Options)) (*sqs.ListQueuesOutput, error) {
	if in.NextToken == nil {
		return &sqs.ListQueuesOutput{NextToken: aws.String("more")}, nil
	}
	return &sqs.ListQueuesOutput{QueueUrls: []string{"https://sqs.ap-northeast-2.amazonaws.com/111122223333/demo-orders"}}, nil
}
func (fakeStores) ListTables(_ context.Context, in *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	if in.ExclusiveStartTableName == nil {
		return &dynamodb.ListTablesOutput{LastEvaluatedTableName: aws.String("more")}, nil
	}
	return &dynamodb.ListTablesOutput{TableNames: []string{"demo-carts"}}, nil
}

func TestUntaggedAndDeploymentSources(t *testing.T) {
	clients := fakeClients()
	clients.Regions[0].Queues = fakeStores{}
	clients.Regions[0].Tables = fakeStores{}
	dir := t.TempDir()
	clients.WorkflowDirs = []string{dir}
	workflow := `env:
  CLUSTER: demo-core
jobs:
  release:
    env:
      SERVICE: demo-api
    steps:
      - uses: aws-actions/amazon-ecs-deploy-task-definition@v2
        with:
          cluster: ${{ env.CLUSTER }}
          service: ${{ env.SERVICE }}
  restart:
    steps:
      - run: aws ecs update-service --cluster "$CLUSTER" --service demo-api
  wrong:
    steps:
      - run: aws ecs update-service --region us-west-2 --cluster demo-core --service demo-api
`
	if err := os.WriteFile(filepath.Join(dir, "deploy.yml"), []byte(workflow), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := Collect(context.Background(), clients)
	if err != nil {
		t.Fatal(err)
	}
	blocks := blocksByLabel(res)
	if blocks[fQueue].Kind != lang.KindQueue || blocks[fTable].Kind != lang.KindDatabase {
		t.Fatal("missing untagged stores")
	}
	seen := map[[2]string]bool{}
	counts := map[string]int{}
	for _, f := range res.Files {
		for _, b := range f.Blocks {
			if b.Kind != lang.KindConnection {
				continue
			}
			pair := [2]string{attr(b, "from"), attr(b, "to")}
			if seen[pair] {
				t.Errorf("duplicate pair %v", pair)
			}
			seen[pair] = true
			via := attr(b, "via")
			counts[via]++
			evidence := attr(b, "evidence")
			if via == "workflow" && (!strings.Contains(evidence, "release") || !strings.Contains(evidence, "restart") || strings.Contains(evidence, "wrong")) {
				t.Error(evidence)
			}
			if via == "alb_rule" && !strings.Contains(evidence, "allows") {
				t.Error("missing SG corroboration")
			}
			if via == "security_group" && attr(b, "kind") != "network_allow" {
				t.Error("permission treated as dependency")
			}
		}
	}
	if counts["workflow"] != 1 || counts["image"] != 1 || counts["secret_ref"] != 2 {
		t.Error(counts)
	}
}

func TestEndpointFormats(t *testing.T) {
	c := collector{partition: "aws", kindOf: map[string]lang.Kind{fDB: lang.KindDatabase, fBucket: lang.KindBucket, fTable: lang.KindDatabase}, hosts: map[string]string{fDBHost: fDB, fSLHost: fServerless}}
	for input, want := range map[string]string{
		"jdbc:postgresql://" + fDBHost + ":5432/orders?ssl=true":                fDB,
		"rediss://user:pass@" + fSLHost + ":6379/0":                             fServerless,
		"https://s3.ap-northeast-2.amazonaws.com/demo-assets-111122223333/file": fBucket,
		fBucket + "/object":     fBucket,
		fTable + "/index/by-id": fTable,
	} {
		if got, ok := c.resolve(input); !ok || got != want {
			t.Errorf("expected %s, got %s", want, got)
		}
	}
	c.host(fDBHost, fTable)
	if _, ok := c.resolve(fDBHost); ok {
		t.Error("ambiguous host")
	}
}
