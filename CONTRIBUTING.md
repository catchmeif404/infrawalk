# Contributing

## Setup

Use Go 1.27.5 or later. For viewer changes use Node.js 22.18+ and npm. Start from the repository root.

```bash
go vet ./...
go test ./...
go run ./cmd/infrawalk serve examples/demo
```

For viewer changes, run the following from the repository root after stopping the server.

```bash
cd viewer
npm ci
npm test
npm run build
cd ..
go test ./internal/serve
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
- Error messages point at the file and line and say how to fix the problem. Package-specific golden files in `testdata/` hold
  the expected output; run the package tests with `-update` after an intended change and review the diff.

## Documentation

Keep [English](README.md) and [Korean](README.ko.md) entry points in sync. Put longer workflows
in the [user guide](docs/README.md) and its [Korean edition](docs/README.ko.md).
Capture screenshots using a temporary copy of `examples/demo`. The README walkthroughs use the dark
theme with the simulated Cloudflare warning fixture omitted from the copy. Keep the original fixture in
the demo so readers can explore partial syncs.

The [plugin protocol](docs/PLUGINS.md#protocol-version-1), [AWS read policy](docs/aws/readonly-policy.json)
and [3D asset conventions](docs/BRAND.md#3d-asset-conventions) cover extension points.

## Documentation

From the repository root, use Node.js 22.18+ and npm.

```bash
cd docs
npm ci
npm run dev
```

Run `npm run build` to check internal links and generate the static site in `.vitepress/dist/`.
Use `npm run preview` to serve the build locally. For a subpath, build with
`npm run build -- --base /infrawalk/`. The viewer and CLI do not require Node to serve a map.

Keep `guide/` and `ko/guide/` in sync. Update the sidebar in `.vitepress/config.mts` and the two
GitHub indexes (`README*.md`) when adding pages. Keep design notes and reviews out of the site.

## Browser demo

Run `npm run build:demo` in `viewer/` after `npm ci` to produce the static tour in `viewer/dist/`.
Serve the directory over HTTP. The build reads only the embedded store from `examples.CopyDemo`.
Verify the three steps on desktop and mobile, both languages, and the feedback link.
The static viewer must not contact a cloud console, request a token, import files or open a live event stream.
The regular `npm run build` still targets `internal/serve/dist/`.
