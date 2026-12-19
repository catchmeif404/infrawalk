# CLI reference

Run commands inside a map folder. Most accept a final directory argument. Use `infrawalk <command> --help` to see defaults.

## demo

Start a read-only copy of the built-in map from any directory. The browser opens automatically. Use `--no-open` to print the URL only. Ctrl+C stops the server and removes the temporary map.

```bash
infrawalk demo
infrawalk demo --no-open
```

## init

Create a folder and starter file. For Railway, select a workspace with `--workspace`.

```bash
infrawalk init my-map
infrawalk init railway railway-map
```

## connect aws

Write a source configuration. Use `--env-credentials` instead of `--profile` for the SDK credential chain.

```bash
infrawalk connect aws --name aws --profile my-readonly --region ap-northeast-2
```

## plugins

Check installed collectors against configured sources.

```bash
infrawalk plugins
```

## validate

Check local files. JSON output is suitable for scripts. Warnings can accompany a successful exit.

```bash
infrawalk validate --format json
```

## serve

Open a local viewer. With `--edit`, keep the full printed URL private. Bind edits to loopback.

```bash
infrawalk serve
infrawalk serve --edit --addr 127.0.0.1:4330
```

## space

Copy the current map or create an empty proposal. Use `--dir` to select the map folder.

```bash
infrawalk space list
infrawalk space new "Split batch"
infrawalk space new "New design" --from empty
```

## plan

Check the last snapshot. Add `--refresh` for a live read without saving it. Exit codes are 0 (clean), 2 (changes) and 1 (error).

```bash
infrawalk plan --show-unnamed
infrawalk plan --refresh --source aws
```

## sync

Replace generated snapshots under `observed/`. Omit `--source` to read all configured sources. Use identical `--workflows` paths for refresh and sync.

```bash
infrawalk sync --source aws
```

## mcp

Start a stdio server for an [AI client](mcp.md). Omitting `--read-only` enables edits and provider sync.

```bash
infrawalk mcp --read-only .
```
