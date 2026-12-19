# Collector plugins

`aws` is built into infrawalk. Everything else is read by a **plugin**: an executable named
`infrawalk-plugin-<type>` that infrawalk runs for every `source "<type>" "<name>"` block. Plugins can be written
in any language; Go plugins can use the [`plugin`](https://github.com/catchmeif404/infrawalk/tree/main/plugin) package.

```hcl
source "cloudflare" "edge" {
  token_env = "CLOUDFLARE_API_TOKEN"   # the NAME of the variable, never the token
  config = {
    account_id = "0123456789abcdef0123456789abcdef"
  }
}
```

```bash
infrawalk plugins      # what is installed, and whether every source in this directory can run
infrawalk sync         # runs aws and every plugin, writes observed/<type>.<account>.<scope>.iw
```

From the repository root, `go install ./cmd/...` installs the CLI and all three collectors. The commands below install individual plugins from the same checkout.
infrawalk looks in `$INFRAWALK_PLUGIN_PATH` first, then `PATH`, then next to the infrawalk executable.

## Across providers

Each plugin reads one provider, so infrawalk links them afterwards by host name: a DNS record (from Route 53 or
the Cloudflare plugin) is connected to the website, service or function whose domains (`routes`) contain the record's name,
or the host its CNAME points at. A Cloudflare record `api.example.com` → `x.up.railway.app` therefore links to the
Railway service with that domain. These links are derived when the map is read, never written to a file, and
wildcard routes are not used. Pages API endpoints can also match a load balancer. Add a manual `connection` for dependencies you verify separately.

## Plugins in this repository

### `cloudflare`

```bash
go install ./cmd/infrawalk-plugin-cloudflare
```

Reads one account: DNS records (A, AAAA, CNAME; proxied A/AAAA records hide the origin IP, CNAME targets are kept), Workers with their routes,
custom domains and bindings (D1, R2, KV, Queues, service bindings, secret **names**), Pages projects, D1
databases, R2 buckets, KV namespaces and Queues. Connections come from bindings and from routes/custom domains
that match a DNS record. Plain-text Worker variables are never written, not even their names.

Pages projects use `website`. Workers use `function`. Old Pages blocks retain their IDs and local references.
Production Pages bindings can link to Workers, KV, R2 and D1. For plain HTTP(S) deployment variables whose
names contain API, SERVER, BACKEND or ENDPOINT, the collector saves SHA-256 hashes of normalized hostnames
in `endpoint_hashes`. No variable names, paths, credentials or query strings are saved. The model links a
website to a unique matching route or resolved DNS target, including a load balancer in another provider.
When several configured hosts share a load balancer, the viewer follows each host to matching ECS listener rules. These are configuration references. Preview variables and secret bindings are excluded.

Create an API token (My Profile → API Tokens → Create Custom Token) with **read** permissions only, and set an
expiry and client IP filtering if you can:

| Scope | Permission |
|---|---|
| Account | Account Settings: Read, Workers Scripts: Read, D1: Read, Workers R2 Storage: Read, Workers KV Storage: Read, Queues: Read, Cloudflare Pages: Read |
| Zone (all zones of the account) | Zone: Read, DNS: Read, Workers Routes: Read |

On your own machine you can borrow the wrangler login instead of creating a token: `config = { auth = "wrangler" }`.
That login can write, so prefer a read-only token for anything shared or scheduled; the plugin still sends only GET.
Its OAuth scopes may not include DNS or R2 reads; those products are then skipped with a warning.

A missing permission is not fatal: that product is skipped with a warning. Put the token in `CLOUDFLARE_API_TOKEN`
(or the variable `token_env` names). If the token can see several accounts, set `config = { account_id = "…" }`.
Cloudflare has no GitHub OIDC federation for its API yet, so CI needs the token as a repository secret.

### `supabase`

```bash
go install ./cmd/infrawalk-plugin-supabase
```

Reads one organization: each project as a box, with its Postgres database (version), Edge Functions and
Storage buckets (public or not). It never calls the endpoints that return API keys or secrets. Connections
between your app and Supabase are not visible to the API; write them by hand (the demo has one).

Use a **scoped personal access token** (Account → Access Tokens), limited to the organization or project, with
read-only permissions:

| Permission | Access |
|---|---|
| Organization (to list it) | Read only |
| Project settings / Projects | Read only |
| Edge Functions | Read only |
| Storage | Read only |

Do not use a legacy token (it has your whole account's rights). A missing permission skips that product with a
warning. Put the token in `SUPABASE_ACCESS_TOKEN` (or the variable `token_env` names). Set
`config = { organization_id = "…" }` when the token sees several organizations, and `project_ref` to read one
project only. Supabase has no GitHub OIDC for the Management API yet, so CI needs the token as a secret.

### `railway`

```bash
go install ./cmd/infrawalk-plugin-railway
```

Reads one workspace: each project as a box and, in one environment (`production` unless
`config = { environment = "…" }`), its services. A service whose image is Postgres, MySQL, MariaDB or MongoDB
becomes a `database`, Redis, Valkey, Dragonfly or KeyDB a `cache`, anything else a `service` with its image or
repository, region, replicas, latest deployment status and domains. Railway Buckets become `bucket`.

Railway's API is GraphQL, and its tokens cannot be limited to reading. The plugin therefore uses
`plugin.GraphQLQueryOnlyClient`, which only lets GraphQL **queries** reach the API and refuses mutations and
subscriptions. It never asks for variables or environment config, because those return secret values; for the
same reason it cannot see which service talks to which, so write those connections by hand.

On your own machine you can borrow the Railway CLI login instead: `config = { auth = "railway-cli" }` (run
`railway whoami` first if it has expired).

Use an **account or workspace token** (Account Settings → Tokens; pick the workspace to limit it) in
`RAILWAY_API_TOKEN`. Project tokens only see one environment and are not supported yet. Set `workspace_id` when
the token sees several workspaces, `project_id` to read one project. Railway has no OIDC for its API, so CI needs
the token as a secret.

## Rules for plugins

- **Read only.** Send only GET (or HEAD) requests; in Go, use `plugin.ReadOnlyClient`, which refuses anything else.
  For a GraphQL API, send only queries: `plugin.GraphQLQueryOnlyClient` refuses mutations and subscriptions.
- **Tokens stay in the environment.** Read the token from the variable `token_env` names (or your default). Ask
  users for the narrowest read-only token the provider offers. Never print a token, and never put secret values,
  environment variable values, connection strings or pre-signed URLs in the response: infrawalk checks every
  value and refuses to write the files if one looks like a credential.
- **Use the shared kinds.** Map resources onto infrawalk's kinds so maps work without the plugin installed:
  `account` (with `provider`), `project`, `website`, `function`, `database`, `cache`, `kv`, `queue`, `bucket`, `dns_record`,
  `external`, and `connection`. Attributes must exist in the schema (`internal/lang/schema.go`); `platform` says
  which product it is (`d1`, `r2`, `cloudflare-workers`, ...).
- **Labels are stable IDs** in the provider, unique per kind within the account. References between blocks (`account`,
  `project`, connection `from`/`to`) are those labels as strings.
- Progress and warnings go to **stderr**; partial failures (a permission missing for one product) belong in
  `warnings`, not in a failed run. infrawalk writes them to `observed/<type>.<account>.sync.iw` as a `sync_status`
  block, so the map shows it is incomplete. Write each warning as "what: why" without secret values.

## Protocol (version 1)

### `infrawalk-plugin-<type> describe`

Prints a description:

```json
{
  "protocol": 1,
  "name": "cloudflare",
  "version": "0.1.0",
  "description": "Cloudflare: zones, DNS, Workers, D1, R2, KV, Queues, Pages (read-only)",
  "token_env": "CLOUDFLARE_API_TOKEN",
  "config": [{ "name": "account_id", "description": "Account to read", "required": false }]
}
```

### `infrawalk-plugin-<type> collect`

Reads a request on stdin:

```json
{ "protocol": 1, "source": { "name": "edge", "token_env": "CLOUDFLARE_API_TOKEN", "config": { "account_id": "…" } } }
```

Prints a response on stdout:

```json
{
  "protocol": 1,
  "account": "0123456789abcdef0123456789abcdef",
  "files": [
    {
      "scope": "global",
      "blocks": [
        { "kind": "account", "label": "0123…", "attrs": [
          { "name": "provider", "type": "string", "string": "cloudflare" },
          { "name": "title", "type": "string", "string": "Demo" } ] },
        { "kind": "function", "label": "api", "attrs": [
          { "name": "account", "type": "string", "string": "0123…" },
          { "name": "platform", "type": "string", "string": "cloudflare-workers" },
          { "name": "secrets", "type": "list", "list": ["PAYMENT_KEY"] } ] },
        { "kind": "connection", "label": "binding/api->orders", "attrs": [
          { "name": "from", "type": "string", "string": "api" },
          { "name": "to", "type": "string", "string": "4b1e…" },
          { "name": "kind", "type": "string", "string": "sql" },
          { "name": "via", "type": "string", "string": "binding" } ] }
      ]
    }
  ],
  "warnings": ["queues: the token cannot read Queues"]
}
```

Value types: `string`, `bool`, `number`, `list` (of strings) and `map` (of strings). A non-zero exit status with a
message on stderr fails the source; infrawalk shows the message.

infrawalk checks the response before writing anything: protocol version, known kinds (no `system`, `note` or
`target`), attributes allowed for the kind with the right type, no `id`, unique labels, and file-name-safe
`account` and `scope`. Then the usual secret check runs.
