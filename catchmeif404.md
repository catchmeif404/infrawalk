# infrawalk — repo guide

Open-source tool (Apache-2.0): write infrastructure in HCL, sync AWS read-only, walk the current state as a
3D box-in-box map. Started 2026-12-16 (owner decision); private repo `catchmeif404/infrawalk` until the owner
approves making it public. The workspace guide (`../CLAUDE.md`) applies on top. Design (Korean): `docs/DESIGN.md`.

## Rules every change follows

- **No employer or client infrastructure data, ever.** Examples and tests use fake data only: account `111122223333`, private or
  documentation IPs (`10.x`, `203.0.113.x`), `demo-*` names. Real maps are synced outside this repo
  (`.gitignore` blocks `*.iw.hcl` and `observed/` at the root).
- **AWS is read-only.** Collectors call only `Describe*`/`List*`/`Get*` APIs; never add a create/update/delete call.
- **Names, never secret values.** Secrets by name only, key IDs at most 8 characters; `internal/secrets` rejects
  anything that looks like a credential, and its diagnostics never echo the value.
- **Web is read-only.** Edits go through files or MCP.
- Keep HCL as HCL: add blocks/attributes in `internal/lang/schema.go`, never new syntax.

## Layout

| Path | What |
|---|---|
| `cmd/infrawalk` | CLI (cobra). `validate` today; `sync`, `plan`, `serve`, `mcp` follow |
| `internal/lang` | Block schema, file loading, decoding to typed values with source ranges |
| `internal/model` | Merge observed + hand-written blocks by `aws_id`, resolve references, parents, targets |
| `internal/secrets` | Credential patterns |
| `internal/validate` | `validate` checks and text/JSON output; golden cases in `testdata/cases/<name>/` |
| `examples/demo` | Fake example: hand-written files + `observed/` |

## Commands

```bash
go test ./...                              # all tests
go test ./internal/validate -update        # rewrite golden expected.txt after an intended output change
go run ./cmd/infrawalk validate examples/demo
```

Status: stage 1 (language + `validate`) done 2026-12-16. Next: `sync` (stage 2), `plan`, viewer, MCP.
