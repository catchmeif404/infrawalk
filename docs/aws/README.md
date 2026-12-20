# AWS access for `infrawalk sync`

`sync` only reads. It calls the operations in [`readonly-policy.json`](readonly-policy.json) and nothing else;
a test in `internal/collect/aws` fails if the code and this policy drift apart, and another fails if any
operation the collector can reach is not a `Describe*`, `List*` or `Get*` call.

No long-lived keys are needed.

## Database and storage evidence

Allow `rds:DescribeDBClusters` to collect cluster writer and reader endpoints and managed secret references. Allow `elasticloadbalancing:DescribeLoadBalancerAttributes` to link an enabled access log destination to an existing S3 bucket. Missing permission can leave these links out of the map. Neither operation retrieves secret values or log objects.

A known database endpoint in a connection string can identify the target. A custom secret name alone cannot. If the endpoint exists only in an app's configuration, [inspect a selected local file](../guide/cli.md#infer) without connecting a repository.

## Keeping connections accurate

**An AWS read-only profile is enough to get started.** The default AWS collector works without
application repository access, AI, or permission to retrieve secret values. The map describes
configuration at the last sync. It cannot confirm which connections carried traffic.

### Make dependencies discoverable

| What you control | What helps infrawalk |
| --- | --- |
| ECS task definitions and Lambda configuration | If your policy allows it, supply the **non-sensitive host** separately, for example `DB_HOST` or `REDIS_HOST`. Use the actual endpoint of the collected resource. Keep credentials in a secret. Matching uses the value, so a variable named `DB_HOST` alone proves nothing. |
| Database secrets | A reference to the exact RDS-managed master secret ARN can identify its DB. A custom secret containing an entire connection string usually reveals only a secret reference. Keep it private and record the verified dependency in the map. |
| Storage and messaging | Use a bucket ARN or S3 URI, a queue URL, or a table ARN in service configuration. Prefer unique identifiers when names repeat across regions. |
| Inventory | Include each relevant region in `regions` and check the [read policy](readonly-policy.json) after upgrades. A Resource Explorer view covering the intended resources improves supplemental discovery. With the tagging fallback, consistently tag resources you want listed. |

Security group and NAT rules show **Network access**. A shared rule alone cannot identify which
service uses a database. Flow Logs, database logs and Performance Insights are not inputs to this collector.
Local GitHub Actions files are optional. If you use `--workflows`, pass the same directories to
`plan --refresh` and `sync` on every run so deployment links stay comparable.

### After a deployment or resource replacement

1. Run `infrawalk plan --refresh` from the map directory to preview changes. Exit code 2 means changes were found.
   Check missing permissions and regions before treating a disappearance as a deletion.
2. Run `infrawalk sync` to update `observed/`. Review incomplete-source warnings. For frequent changes,
   run this after deployments or adapt the [daily CI example](github-actions-sync.yml).
3. Keep verified manual links in a separate file such as `connections.iw` beside `infrawalk.iw`.
   Use [resource IDs and manual connections](../LANGUAGE.md) and add the reason to the connection note.
   When a resource is replaced, check its ID. When a service switches databases, check the destination
   even if both databases still exist. Run `infrawalk validate` after edits.

## 연결 정확도 유지하기

[한국어 AWS 가이드](../ko/aws/README.md#연결-정확도-유지하기)

## Locally: an SSO profile

1. Create a role (or an IAM Identity Center permission set) with `readonly-policy.json`.
2. Add a profile for it to `~/.aws/config` and sign in with `aws sso login --profile <name>`.
3. From your map folder, run `infrawalk connect aws --profile prod-infrawalk-readonly`.
   The command creates `aws.source.iw` and uses the configured AWS region. Pass `--region ap-northeast-2,us-east-1` to choose the regions or `--name prod` to choose a different source name.

The equivalent hand-written configuration with both options is:

```hcl
source "aws" "prod" {
  profile = "prod-infrawalk-readonly"
  regions = ["ap-northeast-2", "us-east-1"]
}
```

`role_arn` in the same block makes sync assume that role on top of the profile (useful when one SSO login
reaches several accounts).

## In CI: GitHub Actions OIDC

The same idea Terraform Cloud uses with `app.terraform.io`: the workflow gets a short-lived token from GitHub,
and AWS trades it for read-only credentials.

Create the source once with `infrawalk connect aws --env-credentials --region ap-northeast-2`.
This writes the region to the map and lets the sync job supply the credentials at runtime.

1. In IAM, add the identity provider `token.actions.githubusercontent.com` (audience `sts.amazonaws.com`).
2. Create a role with `readonly-policy.json` and the trust policy in
   [`github-oidc-trust.json`](github-oidc-trust.json). Replace the account ID and the `sub` condition with
   your repository and branch.
3. In the workflow, give the job `permissions: id-token: write`, run
   `aws-actions/configure-aws-credentials` with `role-to-assume`, then run
   `infrawalk sync --env-credentials` so the profile in the `source` block is ignored.

[`github-actions-sync.yml`](github-actions-sync.yml) runs `plan --refresh` every morning and opens a pull request when the observed files change. Its `go install …@latest` step assumes the runner can fetch the module. For a private checkout, build the CLI from an authorized copy of the source with `go install ./cmd/infrawalk` before running the job in your map folder.

## AWS discovery

The built-in collector reads VPCs, subnet routing, NAT gateways, security groups, EC2, ECS clusters and services,
load balancer listeners, RDS, ElastiCache, S3, SQS, DynamoDB, Route 53, Lambda, API Gateway, CloudFront and related IAM roles.
It reads task definitions for ECS services. It does not enumerate running tasks to reconstruct past traffic.

To include deployments from local GitHub Actions files, run the following from your map folder.
Replace the workflow directory with your own. For a multi-source map also pass `--source <name>`.

```bash
infrawalk plan --refresh --workflows /path/to/repo/.github/workflows
infrawalk sync --workflows /path/to/repo/.github/workflows
```

The reader matches explicit cluster and service names in the ECS deploy-task-definition action
and `aws ecs update-service` commands. It resolves simple environment references and skips unresolved
targets. It never runs a workflow. This feature is independent of [GitHub map storage](../guide/github.md).

## What sync can see, and what it writes down

- `sqs:ListQueues` and `dynamodb:ListTables` discover untagged queues and tables directly.
  Refresh the local read policy when upgrading. The viewer separates allowed network paths from configured dependencies.
- Supplemental discovery uses the region’s default Resource Explorer view when available.
  Otherwise `tag:GetResources` lists supported resources that have or had tags. Coverage depends on
  permissions, view filters and supported types. Sync filters out snapshots, log groups and task definitions.
- `ecs:DescribeTaskDefinition` returns container definitions, including plain environment variable values.
  sync never writes environment variables to the observed files (only image, role names and secret identifiers), but the role can read them. Keep secrets in Secrets Manager or SSM Parameter Store.
- `lambda:ListFunctions` returns Lambda environment variables too. If absent, sync tries `lambda:GetFunctionConfiguration`. Like task definition variables, their values
  are only compared in memory with the resources sync knows (queue URLs, table and bucket names, endpoints, ARNs);
  a match becomes a connection whose evidence is the variable *name*. No value is written.
- `apigateway:GET` is limited to the API lists and their resources and integrations (see the second statement
  of the policy), so the role cannot read API keys.
- ECS secret links use the base ARN, omitting JSON selectors and versions. Display names omit the random suffix. A matching RDS-managed secret ARN can identify a DB. Secret values are never fetched.
- Only `A`, `AAAA` and `CNAME` records are kept; `TXT` records often hold verification tokens.
- Only roles that ECS services use, or that an OIDC provider can assume, are kept. Policies are never read.
- Before writing, every value goes through the same credential check as `infrawalk validate`; if anything
  looks like a secret, nothing is written.
