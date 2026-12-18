# infrawalk

A 3D map of your infrastructure: **what is running** is read from your clouds (AWS, Cloudflare, Supabase,
Railway, ...), read-only; **what it means** (names, groups, notes, the connections no API shows, planned changes)
is written by you, as HCL in git. Walk it as boxes inside boxes (account ⊃ VPC ⊃ subnet ⊃ cluster ⊃ service).

Terraform's code builds the infrastructure; infrawalk's code is the knowledge about it. Use it with Terraform or
without: it also maps what was clicked together in a console or deployed to a platform.

[한국어](README.ko.md)

> Status: early development. Everything in this README works: the language, `validate`, `sync`, `plan`, the 3D
> viewer and the MCP server. AWS, Railway and Cloudflare sync have been tested against real accounts (AWS: one
> account with about 200 resources, read with a ReadOnlyAccess profile, in about 10 seconds). Parts a token or role
> cannot read are skipped with warnings and shown on the map.

## Why

- **HCL, not a new syntax.** Files use the same syntax as Terraform; infrawalk only defines its own blocks
  (`vpc`, `subnet`, `cluster`, `service`, `database`, `cache`, `bucket`, `security_group`, `connection`, …).
- **Read-only.** `sync` only calls AWS `Describe`/`List`/`Get` APIs, with an SSO profile locally or a
  GitHub Actions OIDC role in CI. No long-lived keys.
- **Your notes survive syncs.** `sync` overwrites only `observed/`. Your files link to synced resources by
  `id` and add names, groups (`system`) and notes.
- **Work spaces for designs.** Copy the current map into `spaces/<name>/` (or start empty) and redesign anything
  there; the viewer shows what each space adds, removes and moves against the current map.
- **No secrets in files.** Secrets are kept by name only; values that look like credentials are rejected.

## Example

To build a map from an empty folder, start with the [map language guide](docs/LANGUAGE.md).

```hcl
# store.iw — written by you
system "store" {
  title = "Store"
  color = "#2F6BEB"
}

service "api" {
  id = "arn:aws:ecs:ap-northeast-2:111122223333:service/demo-core/demo-api"
  title  = "Store API"
  system = system.store
}

note "api-payments" {
  on   = service.api
  text = "Payment callbacks arrive only on /payments/callback."
}
```

To design a change, make a work space: a copy of the map you can change freely.

```bash
infrawalk space new "Move batch work to its own cluster"   # spaces/move-batch-work-to-its-own-cluster/
infrawalk space new "Greenfield" --from empty
```

A full example with fake data is in [`examples/demo`](examples/demo).

## Install and run

The release archive contains the CLI and all official collectors. Extract them to the same directory and add that directory to PATH.

Run `infrawalk init my-map` to create a folder with a blank `infrawalk.iw`. Edit the file to [write a map](docs/LANGUAGE.md) or [connect an AWS source](docs/aws/README.md).

From the map folder, run `infrawalk connect aws --profile my-readonly` to add an AWS source. Use `--region ap-northeast-2` if your AWS profile has no region.

### Map a Railway account

If `railway whoami` shows you are signed in, run:

```bash
infrawalk init railway my-map
cd my-map
infrawalk sync
infrawalk serve
```

Open the printed URL. If the default port is busy, the viewer picks a free local port.
If you have multiple Railway workspaces, use `--workspace <id>` with `init` or add `workspace_id` to the generated source.
For MCP, point your client at the command `infrawalk mcp /absolute/path/to/my-map`.

```bash
codex mcp add infrawalk-my-map -- infrawalk mcp /absolute/path/to/my-map
claude mcp add infrawalk-my-map -- infrawalk mcp /absolute/path/to/my-map
```

### Run the sample from source

Requires Go 1.27 or newer.

```bash
git clone https://github.com/catchmeif404/infrawalk && cd infrawalk
go run ./cmd/infrawalk validate examples/demo
```

Errors point at the file, line and column, with a suggestion when one is close:

```
Error: Unknown reference

  on store.iw line 3, in cluster "core":
   3:   vpc = vpc.mian

No vpc named "mian". Did you mean "main"?
```

`infrawalk validate --format json` prints the same diagnostics for CI and tools. Exit code 0 means valid
(warnings allowed), 1 means errors.

## Sync AWS

```hcl
source "aws" "prod" {
  profile = "prod-infrawalk-readonly"   # an SSO profile with the read-only policy
  regions = ["ap-northeast-2"]
}
```

```bash
infrawalk sync            # rewrites observed/<account>.<region>.iw, then validates
infrawalk sync --env-credentials   # in CI, with GitHub Actions OIDC
```

sync reads VPCs, subnets (public or private from their route tables), NAT gateways, security groups, ECS
clusters and services, EC2 instances, load balancers and their rules, RDS, ElastiCache (including Serverless), S3,
Route 53, Lambda, API Gateway, CloudFront and the IAM roles services use. It infers connections from what AWS configuration states:
security group references, NAT IPs, load balancer rules, DNS records, Lambda triggers, API Gateway
integrations, CloudFront origins, and **environment variables** of ECS tasks and Lambda functions whose value is a
known queue URL, table, bucket, endpoint or ARN (the variable name is the evidence; values are never written). Secrets are recorded by name only.

When a source cannot read part of an account (a missing permission, an HTTP 403), sync still writes the rest and
records what it skipped in `observed/<account>.sync.iw` (`sync_status`). `validate` warns about it, the viewer shows a
banner and an "incomplete" badge on the account, and MCP `overview` lists it, so a partial map never looks complete.
The next sync that reads everything removes the file. IAM policy, OIDC setup and what sync can see:
[`docs/aws`](docs/aws/README.md).

Every other resource in the account is **listed** too (Lambda, SQS, DynamoDB, CloudFront, API Gateway, ECR, ...):
through Resource Explorer when the region has a default view, otherwise through the tagging API (tagged resources
only). Sync knows their type and region, not where they sit or what they talk to, so they start in the account-wide
box. Place them by hand or let an AI do it over MCP: `annotate` with `in` moves one into its VPC, subnet, cluster or
project, and `upsert_block` adds its connections. A parent written by hand wins over the one sync found.

```hcl
function "thumbs" {
  id  = "arn:aws:lambda:ap-northeast-2:111122223333:function:demo-thumbs"
  vpc = vpc.main
}
```

## Other providers: plugins

AWS is built in. Other providers are read by plugins, executables named `infrawalk-plugin-<type>` that infrawalk
runs for `source "<type>"` blocks; tokens stay in environment variables (`token_env`). See
[docs/PLUGINS.md](docs/PLUGINS.md) for the protocol and the rules (read-only, no secret values, shared kinds).

Providers are linked by host name: a Cloudflare record whose name or CNAME target is a Railway service's domain
becomes a connection to that service.

| Plugin | Reads |
|---|---|
| `infrawalk-plugin-cloudflare` (this repo) | DNS, Workers (routes, custom domains, bindings), Pages, D1, R2, KV, Queues |
| `infrawalk-plugin-supabase` (this repo) | Projects, Postgres, Edge Functions, Storage buckets (scoped read-only token) |
| `infrawalk-plugin-railway` (this repo) | Projects, services (app, database or cache by image), domains, buckets in one environment |

## Plan

```bash
infrawalk plan             # hand-written files vs the last sync: names whose id is gone, broken notes
infrawalk plan --refresh   # also AWS now vs the last sync, without writing anything
```

```
AWS now, compared with the last sync:
  + bucket "demo-new-111122223333"
  - cache "demo-sessions"
  ~ security_group "demo-data"
      + inbound { cidr="0.0.0.0/0" ports="5432" protocol="tcp" }
  ~ database.main
      version: "16.4" → "16.6"
```

Exit code 0 means no changes, 2 means changes (like `terraform plan -detailed-exitcode`), 1 means errors.
[`docs/aws/github-actions-sync.yml`](docs/aws/github-actions-sync.yml) runs it every morning and opens a pull
request when AWS changed.

## Walk the map

```bash
infrawalk serve examples/demo   # http://127.0.0.1:4310
```

- Boxes inside boxes: account ⊃ VPC ⊃ public/private subnets ⊃ cluster ⊃ service. Account-wide resources (S3,
  DNS, IAM roles) sit in their own box, things outside AWS in another.
- Click a box to walk into it, a resource to see its panel: details, security group rules, role and secret
  names, notes, and every connection with the reason sync inferred it. Its connections light up; click one to
  follow it.
- Clicking a resource flies the camera to it and everything it connects to, wherever those sit, fades the rest,
  and tags each of its lines with the connection kind; Esc goes back.
- The whole map starts quiet: connections are bundled between accounts and VPCs, and icons are drawn larger. Walk
  into a box or hover a resource to see each line. The map refits when the window changes size.
- The panel summarises what a box holds and lists its connections by kind (HTTP, SQL, queue, DNS, ...): open a kind
  to list them, untick it to hide them on the map. Hovering a resource lights up its connections; a resource's
  routes and URLs are links.
- Light and dark themes. Deployment health shows as a light on each resource, and boxes count what failed inside
  them.
- Switch between the current map and each work space (or press `T`). A space copied from the current map is
  compared with it: removed resources are red, moved ones blue, new ones yellow, with a summary in the panel.
- `/` searches names, IDs, images, roles and secret names. The address keeps the view, so links can be shared.
- The page reloads when files change, and it is read-only: the server accepts only `GET`. English and Korean.
- `infrawalk serve --edit` (loopback only; open the printed address, which carries a token) lets you edit on the
  page: press **Edit** (`E`), drag parts (VPC, cluster, service, database …) from the palette onto a box, rename a
  resource or box, pick its system, add or remove notes, drag a resource onto a box to move it there, drag the + above a selected resource onto another to connect them (pick the kind, add the evidence),
  remove hand-written connections, and undo with ⌘Z. Only hand-written `*.iw` files change, never observed files or
  the cloud; review them with `git diff`. **+ Work space** copies the current map (or starts empty); inside a space
  anything can change: add to a box, remove a resource with what points at it, rename or delete the space. An old
  `target` block gets a button that turns it into a work space (docs/SPACES.md, docs/EDIT.md).

## Let an AI complete the map (MCP)

Sync reads what is running; an AI can add what it means. Connect the MCP server to your AI tool:

```bash
# Claude Code
claude mcp add infrawalk -- infrawalk mcp /path/to/your/map
```

```json
// Claude Desktop (claude_desktop_config.json) or Cursor (.cursor/mcp.json)
{ "mcpServers": { "infrawalk": { "command": "infrawalk", "args": ["mcp", "/path/to/your/map"] } } }
```

Then run the **`complete_map`** prompt (in Claude Code: `/mcp__infrawalk__complete_map app/ infra/`) with the
folders to read. The AI lists the resources sync only listed, finds evidence in your config, IaC and docs, names
and places them, adds connections (`connect`) with a note on the evidence, leaves a note where it is unsure, and validates.
Try it on the demo: `examples/demo/app` is a made-up app whose config explains the demo's listed resources.

| Tool | What it does |
|---|---|
| `overview`, `list_resources`, `get_resource` | Read the map: counts, unnamed and listed-only resources, one resource with its rules, roles, notes and connections |
| `validate`, `plan`, `sync` | The same as the commands (`plan` can refresh from AWS; `sync` rewrites observed files only) |
| `annotate`, `add_note`, `connect` | Name a synced resource by its ID and place it (`in`), add a note, add a connection with its evidence |
| `upsert_block`, `remove_block`, `add_move` | Any hand-written block, including systems and connections |
| `list_spaces`, `new_space` | Work spaces; `upsert_block`, `remove_block`, `connect` and `add_note` take `space` to edit one |

Edits keep comments and formatting, refuse values that look like credentials, never touch observed files, and
are undone if the directory would no longer validate.

## Files

| File | Written by | Holds |
|---|---|---|
| `*.iw` | you (or an AI through MCP) | names, systems, notes, hand-written resources, sync settings |
| `spaces/<name>/*.iw` | you, the viewer or an AI | a work space: a map of its own for a design, never synced |
| `observed/*.iw` | `infrawalk sync` only | what AWS has now; block labels are IDs |

## Contributing and security

[CONTRIBUTING.md](CONTRIBUTING.md) explains the setup and the rules every change follows (fake data only, AWS
read-only, names never secrets). Report vulnerabilities privately: [SECURITY.md](SECURITY.md).

## License

[Apache-2.0](LICENSE)
