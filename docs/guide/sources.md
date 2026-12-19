# Start a map

| Goal | Start here |
| --- | --- |
| Draw a design offline | `infrawalk init my-map`, then follow [Write your first map](../LANGUAGE.md#write-your-first-map). |
| Read AWS | [Add an AWS profile and region](aws.md). Check the [collector permissions](../aws/readonly-policy.json). |
| Read Cloudflare | [Configure a Cloudflare source](../PLUGINS.md#cloudflare) for Workers, Pages, DNS, D1, R2, KV and Queues. |
| Read Supabase | [Choose an organization or project](../PLUGINS.md#supabase) for Postgres, Edge Functions and Storage. |
| Read Railway | [Use the Railway CLI](#map-a-railway-account) or [configure a token](../PLUGINS.md#railway). |

## Map a Railway account

```bash
railway whoami
infrawalk init railway railway-map
cd railway-map
infrawalk plugins
infrawalk sync
infrawalk serve
```

If you have several workspaces, pass `--workspace <id>` to `init railway`. The default environment is
`production`. See [Railway configuration](../PLUGINS.md#railway) to change it.

## Combine providers

Put each source in its own file in the same map folder. For instance, add the
[Cloudflare block](../PLUGINS.md) to `edge.iw` alongside `aws.source.iw`. Run `infrawalk plugins` to check
the collectors and `infrawalk sync --source edge` to refresh just the source named `edge`.
Run `infrawalk sync` to refresh every configured source.

| Location | Contents | How to update it |
| --- | --- | --- |
| `*.iw` | Sources, names, notes and connections | Edit the files, use the viewer or connect MCP |
| `observed/*.iw` | Collected configuration and coverage warnings | Run `sync` |
| `spaces/<name>/*.iw` | A complete design proposal | Edit that work space |
| `.infrawalk/github-*/` | Local copies opened from GitHub | Reopen the saved directory or fetch a fresh copy |

Use a resource's `id` to attach a stable local name. The [language guide](../LANGUAGE.md) covers references,
legacy `.iw.hcl` files and adding evidence by hand.
