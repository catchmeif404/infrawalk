// Run with: npm test (node --test strips the types).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { consoleURL } from '../src/console.ts';

const R = 'ap-northeast-2';
const cases: Array<[string, string, string, string]> = [
  ['service', 'arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api', '', `https://${R}.console.aws.amazon.com/ecs/v2/clusters/demo-core/services/demo-api/health?region=${R}`],
  ['cluster', 'arn:aws:ecs:ap-northeast-2:111122223333:cluster/demo-core', '', `https://${R}.console.aws.amazon.com/ecs/v2/clusters/demo-core/services?region=${R}`],
  ['database', 'arn:aws:rds:ap-northeast-2:111122223333:db:demo-main', '', `https://${R}.console.aws.amazon.com/rds/home?region=${R}#database:id=demo-main;is-cluster=false`],
  ['database', 'arn:aws:dynamodb:ap-northeast-2:111122223333:table/demo-carts', '', `https://${R}.console.aws.amazon.com/dynamodbv2/home?region=${R}#table?name=demo-carts`],
  ['function', 'arn:aws:lambda:ap-northeast-2:111122223333:function:demo-thumbs', '', `https://${R}.console.aws.amazon.com/lambda/home?region=${R}#/functions/demo-thumbs`],
  ['bucket', 'arn:aws:s3:::demo-assets-111122223333', '', 'https://s3.console.aws.amazon.com/s3/buckets/demo-assets-111122223333'],
  ['queue', 'arn:aws:sqs:ap-northeast-2:111122223333:demo-orders', '', `https://${R}.console.aws.amazon.com/sqs/v3/home?region=${R}#/queues/https%3A%2F%2Fsqs.${R}.amazonaws.com%2F111122223333%2Fdemo-orders`],
  ['instance', 'arn:aws:ec2:ap-northeast-2:111122223333:instance/i-0a1b2c3d4e5f60718', '', `https://${R}.console.aws.amazon.com/ec2/home?region=${R}#InstanceDetails:instanceId=i-0a1b2c3d4e5f60718`],
  ['cache', 'arn:aws:elasticache:ap-northeast-2:111122223333:replicationgroup:demo-sessions', '', `https://${R}.console.aws.amazon.com/elasticache/home?region=${R}#/redis/demo-sessions`],
  ['resource', 'arn:aws:cloudfront::111122223333:distribution/E2DEMO0000000', '', 'https://us-east-1.console.aws.amazon.com/cloudfront/v4/home#/distributions/E2DEMO0000000'],
  ['role', 'arn:aws:iam::111122223333:role/demo-api-task', '', 'https://us-east-1.console.aws.amazon.com/iam/home#/roles/details/demo-api-task'],
  ['resource', 'arn:aws:apigateway:ap-northeast-2::/restapis/a1b2c3d4e5', '', `https://${R}.console.aws.amazon.com/apigateway/main/apis/a1b2c3d4e5/resources?api=a1b2c3d4e5&region=${R}`],
  ['resource', 'arn:aws:ecr:ap-northeast-2:111122223333:repository/demo-api', '', `https://${R}.console.aws.amazon.com/ecr/repositories/private/111122223333/demo-api?region=${R}`],
  ['resource', 'arn:aws:sns:ap-northeast-2:111122223333:alerts', '', 'https://console.aws.amazon.com/go/view?arn=arn%3Aaws%3Asns%3Aap-northeast-2%3A111122223333%3Aalerts'],
  ['vpc', 'vpc-0a1b2c3d4e5f60718', R, `https://${R}.console.aws.amazon.com/vpcconsole/home?region=${R}#VpcDetails:VpcId=vpc-0a1b2c3d4e5f60718`],
  ['security_group', 'sg-0a10000000000000a', R, `https://${R}.console.aws.amazon.com/ec2/home?region=${R}#SecurityGroup:groupId=sg-0a10000000000000a`],
  ['vpc', 'vpc-0a1b2c3d4e5f60718', '', ''], // no region known: no guess
  ['dns_record', 'Z0DEMO000000000/api.demo.example./A', R, 'https://us-east-1.console.aws.amazon.com/route53/v2/hostedzones#ListRecordSets/Z0DEMO000000000'],
  ['service', 'railway:project/prj-0001/service/svc-search', '', 'https://railway.com/project/prj-0001/service/svc-search'],
  ['project', 'railway:project/prj-0001', '', 'https://railway.com/project/prj-0001'],
  ['project', 'supabase:project/abcdefghijklmnopqrst', '', 'https://supabase.com/dashboard/project/abcdefghijklmnopqrst'],
  ['function', 'supabase:project/abcdefghijklmnopqrst/function/moderate-review', '', 'https://supabase.com/dashboard/project/abcdefghijklmnopqrst/functions/moderate-review/details'],
  ['function', 'cloudflare:0123456789abcdef0123456789abcdef:worker/demo-edge-api', '', 'https://dash.cloudflare.com/0123456789abcdef0123456789abcdef/workers/services/view/demo-edge-api/production'],
  ['dns_record', 'cloudflare:0123456789abcdef0123456789abcdef:dns/demo.example/rec1', '', 'https://dash.cloudflare.com/0123456789abcdef0123456789abcdef/demo.example/dns/records'],
  ['account', '0123456789abcdef0123456789abcdef', '', 'https://dash.cloudflare.com/0123456789abcdef0123456789abcdef'],
  ['external', 'github', '', ''],
];

test('consoleURL', () => {
  for (const [kind, id, region, want] of cases) assert.equal(consoleURL(kind, id, region), want, `${kind} ${id}`);
});
