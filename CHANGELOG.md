# Changelog

## 0.3.0 — 2026-12-30

- Show runtime connections over World with `serve --live`. They fade after `--live-ttl`, stay separate from configured dependencies and never move the map. Quiet peers and one-way links are listed. Suggested by [Jihhn Gindy](https://dev.to/jihhn_gindy_440d8376d6bb0/comment/40mg4).

## 0.2.0 — 2026-12-20

- Open World for read-only 3D navigation, layers, guided routes and potential dependency impact. Keep editing and comparisons in Map.
- Use Map quality to review automated discovery, missing reads, manual links and evidence.
- For additional AWS coverage, review the updated read policy for `rds:DescribeDBClusters` and `elasticloadbalancing:DescribeLoadBalancerAttributes`.
- Match additional database and S3 configuration formats, RDS cluster endpoints, managed secret references and load balancer access log buckets.
- Review application configuration offline with `infer`. Inspect connection evidence in Map and World.
- Grade local snapshots against a verified map and compare reports with `benchmark --baseline`.

## 0.1.0 — 2026-12-19

- Run `infrawalk demo` to open the bundled store map without cloud credentials. Use `--no-open` to skip launching the browser.
- Install the CLI and all three plugins from GitHub Releases, Homebrew or Go.

### Map files and validation

- Define infrastructure in HCL with `.iw` files. Existing `.iw.hcl` files still load.
- Attach names, systems, notes and connections to collected resources through `id`, which supersedes `aws_id`.
- Check syntax, placement, references and credential patterns with `validate`. Text and JSON diagnostics include source locations.
- Compare hand-written references with the last snapshot using `plan`. Add `--refresh` to check for provider changes without writing a snapshot.

### Read-only collectors

- AWS discovery covers network layout, EC2, ECS, load balancers, RDS, ElastiCache, Lambda, API Gateway, CloudFront, S3, SQS, DynamoDB, Route 53 and related IAM roles.
- Cloudflare, Railway and Supabase run as separate collectors. `infrawalk plugins` checks installed collectors and source configuration.
- Infer connections from routing rules, triggers, bindings, endpoint references and deployment configuration. Group corroborating evidence and distinguish network permissions from application dependencies.
- Classify Cloudflare Pages as websites and Workers as functions. Resolve cross-provider domains and trace matching API hosts through shared load balancers.
- Record incomplete reads as `sync_status` warnings. The CLI, viewer and MCP expose missing coverage.

### Viewer and work spaces

- Explore accounts, VPCs, named subnets, clusters and services in a local 3D viewer with Korean and English interfaces, light and dark themes, search and keyboard navigation.
- Follow dependencies, deployment sources and calling websites. Toggle DNS records and network access separately.
- Use `serve --edit` on loopback to add, place, name and connect resources, edit notes and undo changes.
- Create work spaces from scratch or copy the current map to compare a proposed design. Existing targets can be converted into work spaces.
- Export the current view as PNG and exchange single-map JSON snapshots for read-only exploration.
- Review and commit HCL to a private GitHub repository through GitHub CLI. Open the latest map or restore a revision as an editable local copy.

### MCP and integrations

- Configure a local stdio server from the viewer’s AI menu. `mcp --read-only` limits clients to five local inspection tools.
- The full server includes planning, sync, work space creation, HCL edits and the `complete_map` prompt.
- Use the sample GitHub Actions workflow with OIDC to propose snapshot changes through pull requests.

[User guide](docs/README.md) · [한국어 사용 가이드](docs/README.ko.md) · [Security](SECURITY.md)
