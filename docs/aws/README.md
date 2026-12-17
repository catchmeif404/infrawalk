# AWS access for `infrawalk sync`

`sync` only reads. It calls the operations in [`readonly-policy.json`](readonly-policy.json) and nothing else;
a test in `internal/collect/aws` fails if the code and this policy drift apart, and another fails if any
operation the collector can reach is not a `Describe*`, `List*` or `Get*` call.

No long-lived keys are needed.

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

A complete example that runs `plan --refresh` every morning and opens a pull request with the new observed
files when AWS changed: [`github-actions-sync.yml`](github-actions-sync.yml).

## What sync can see, and what it writes down

- Besides the services it reads in depth, sync **lists** every other resource of the regions it syncs:
  `resource-explorer-2:ListResources` through the region's default view when there is one (every resource), otherwise
  `tag:GetResources` (only resources that have or had a tag; sync warns). For the complete list, turn on Resource
  Explorer once in the console (that is a write, so sync never does it). Listed resources get their ARN, type,
  region and `Name` tag only; snapshots, log groups, task definitions and similar are left out.
- `ecs:DescribeTaskDefinition` returns container definitions, including plain environment variable values.
  sync never writes environment variables to the observed files (only image, role names and secret
  *names*), but the role can read them. Keep secrets in Secrets Manager or SSM Parameter Store.
- `lambda:ListFunctions` returns Lambda environment variables too. Like task definition variables, their values
  are only compared in memory with the resources sync knows (queue URLs, table and bucket names, endpoints, ARNs);
  a match becomes a connection whose evidence is the variable *name*. No value is written.
- `apigateway:GET` is limited to the API lists and their resources and integrations (see the second statement
  of the policy), so the role cannot read API keys.
- Secrets are written by name (Secrets Manager names without the random suffix, SSM parameter paths).
- Only `A`, `AAAA` and `CNAME` records are kept; `TXT` records often hold verification tokens.
- Only roles that ECS services use, or that an OIDC provider can assume, are kept. Policies are never read.
- Before writing, every value goes through the same credential check as `infrawalk validate`; if anything
  looks like a secret, nothing is written.
