# Contributing

## Setup

```bash
go test ./...                                  # Go 1.27+
(cd viewer && npm install && npm run build)    # Node 22+; writes internal/serve/dist
go run ./cmd/infrawalk serve examples/demo
```

The built viewer in `internal/serve/dist` is committed so `go install` works; rebuild and commit it with any
change under `viewer/`. CI checks that it is up to date.

## Rules every change follows

- **Fake data only.** Examples and tests use account `111122223333`, private or documentation IP ranges and
  `demo-*` names. Never commit a real map; sync real accounts in a separate repository.
- **AWS stays read-only.** Add an operation to an interface in `internal/collect/aws/api.go` (it must be a
  `Describe*`, `List*` or `Get*` call) and to `docs/aws/readonly-policy.json`; tests fail if the two differ.
- **Names, never secrets.** Keep secret names, not values; extend `internal/secrets` when a new kind of value
  could carry a credential.
- **HCL stays HCL.** New blocks and attributes go in `internal/lang/schema.go`; no new syntax.
- Error messages point at the file and line and say how to fix the problem. Golden files in `testdata/` hold
  the expected output; run the package tests with `-update` after an intended change and review the diff.
