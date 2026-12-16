# Changelog

## Unreleased (0.1.0)

First version.

- HCL language: infrawalk blocks on HCL syntax (`*.iw.hcl`), with errors that point at file, line and column.
- `validate`: syntax, schema, references, parent boxes, targets and secret values.
- `sync`: read-only AWS collector (VPC, subnets, NAT, security groups, ECS, ALB, RDS, ElastiCache, S3, Route 53,
  IAM roles) with inferred connections; SSO profiles locally, GitHub Actions OIDC in CI.
- `plan`: hand-written files and AWS now against the last sync; exit code 2 on changes.
- `serve`: read-only 3D box-in-box viewer with panels, targets, search, English and Korean.
- `mcp`: MCP server to read the map, run plan and sync, and edit hand-written files safely.
