# infrawalk — repo guide

Open-source tool (Apache-2.0): write infrastructure in HCL, sync AWS read-only, walk the current state as a
3D box-in-box map. Repository: `catchmeif404/infrawalk`. The workspace guide (`../CLAUDE.md`) applies on top. Design (Korean): `docs/DESIGN.md`.

## Rules every change follows

- **No employer or client infrastructure data, ever.** Examples and tests use fake data only: account `111122223333`, private or
  documentation IPs (`10.x`, `203.0.113.x`), `demo-*` names. Real maps are synced outside this repo
  (`.gitignore` blocks `*.iw` and `observed/` at the root).
- **AWS is read-only.** Collectors call only `Describe*`/`List*`/`Get*` APIs; never add a create/update/delete call.
- **Names, never secret values.** Secrets by name only, key IDs at most 8 characters; `internal/secrets` rejects
  anything that looks like a credential, and its diagnostics never echo the value.
- **Web is read-only by default.** Edits go through files or MCP; `serve --edit` (loopback only, a token per run)
  lets the page edit hand-written files through `internal/edit`, never observed files or the cloud (docs/EDIT.md).
- **Plugins only read and never hand over secrets.** Other providers are plugin executables (docs/PLUGINS.md);
  tokens stay in environment variables named by `token_env`. Map onto shared kinds; do not add provider-only kinds.
- Keep HCL as HCL: add blocks/attributes in `internal/lang/schema.go`, never new syntax.

## Layout

| Path | What |
|---|---|
| `cmd/infrawalk` | CLI (cobra): `demo`, `init`, `connect aws`, `validate`, `infer`, `benchmark`, `sync`, `plan`, `serve`, `mcp`, `plugins`, `space` |
| `internal/lang` | Block schema, file loading, decoding to typed values with source ranges |
| `internal/model` | Merge observed + hand-written blocks by `id`, resolve references, parents, targets |
| `internal/secrets` | Credential patterns |
| `internal/observed` | Observed file model, HCL rendering (hclwrite), secret check before write |
| `internal/collect/aws` | Read-only AWS collector behind Describe/List/Get-only interfaces; fakes and golden output in tests |
| `docs/aws` | IAM read-only policy (kept in step with the code by a test), OIDC trust example |
| `internal/benchmark` | Local automation and optional observed-only grading against a verified map |
| `internal/plan` | Drift (last sync vs AWS now) and hand-written checks (missing id, broken notes); exit 2 on changes |
| `internal/view` | Scene for the viewer: which box each resource sits in (account ⊃ VPC ⊃ tier ⊃ cluster), panels, one scene per target |
| `internal/serve` | Read-only HTTP (GET only, CSP), `/api/scene`, SSE `/api/events`, embeds `dist/` |
| `internal/live` | Runtime observations for `serve --live` (docs/LIVE.md): parsing, TTL, limits; never written to the map |
| `viewer/` | TypeScript + three.js + Vite; `npm run build` writes `internal/serve/dist` (committed, so `go install` works) |
| `internal/syncer` | Shared sync run (sources → collector → observed files) for the CLI and MCP |
| `internal/edit` | Safe edits of hand-written files (hclwrite; secret check; validate after write, roll back on new errors) |
| `internal/mcpserver` | MCP tools over stdio (go-sdk); read tools, plan/sync, edit tools through `internal/edit` |
| `plugin/` | Public SDK for collector plugins (protocol types, `Main`, GET-only `ReadOnlyClient`) |
| `internal/pluginrun` | Finds `infrawalk-plugin-<type>` (INFRAWALK_PLUGIN_PATH, PATH), runs describe/collect, checks output against the schema |
| `plugins/cloudflare`, `cmd/infrawalk-plugin-cloudflare` | Cloudflare plugin (GET-only client, bindings → connections); tests against a fake API |
| `plugins/supabase`, `cmd/infrawalk-plugin-supabase` | Supabase plugin (organization → projects → Postgres, Edge Functions, Storage); never calls key/secret endpoints |
| `plugins/railway`, `cmd/infrawalk-plugin-railway` | Railway plugin (GraphQL, query-only client; never asks for variables) |
| `internal/validate` | `validate` checks and text/JSON output; golden cases in `testdata/cases/<name>/` |
| `internal/space` | Work spaces in `spaces/<name>/` (docs/SPACES.md): list, copy the current map, from a target, empty, rename, delete |
| `internal/testutil` | Shared test helpers (`Demo`: the demo plus the old target fixture in `testdata/target`) |
| `examples/demo` | Fake example: hand-written files + `observed/` |
| `examples/p2p` | Fake gossip network and a simulator for `serve --live` |

## Commands

```bash
go test ./...                              # all tests
go test ./internal/validate -update        # rewrite golden expected.txt after an intended output change
go run ./cmd/infrawalk validate examples/demo
(cd viewer && npm install && npm run build)   # after any viewer change; commit internal/serve/dist
go run ./cmd/infrawalk demo --no-open
```

The public repository runs CI on main pushes and pull requests. Releases use version tags. After a release, update both versions in
`server.json` and the image tag in the MCP guides, then run the `mcp-registry` workflow to publish the image and registry entry.
Test sync with the fake provider responses. Never point it at an employer account from this repo.
