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

## infer

Look for DB and S3 references in explicitly selected local configuration files. Run from a directory containing the map and the configuration file below. Replace `service.api` with the owner's exact key, ID or unique title. You can repeat `--config` for another file.

```bash
infrawalk infer ./my-map --config 'service.api=./application.yml'
infrawalk infer ./my-map --config 'service.api=./application.yml' --format hcl
```

For example, these fields can suggest a bucket by its exact name and an RDS instance by a hostname. Both targets must already exist in the map.

```yaml
spring:
  datasource:
    url: jdbc:postgresql://demo-main.c1a2b3c4d5e6.ap-northeast-2.rds.amazonaws.com:5432/orders
aws:
  s3:
    bucket: demo-assets-111122223333
```

- Use a non-sensitive YAML, JSON or properties file (up to 256 KiB each, at most 64 files). The command reads the file locally and checks selected fields. It does not run the app, follow environment placeholders, query AWS or modify files.
- **Definite** means a direct configuration match. **Review** means a hostname matched a unique identifier in the region but does not prove which account owns it. Neither demonstrates runtime use.
- Inspect the text output or use `--format json`. Reports include map names and IDs, so keep them private. `--format hcl` prints suggestions for manual review, with review-only links commented out. Copy accepted blocks into a hand-written map file and run `infrawalk validate`. These links stay manual in [benchmarks](benchmark.md).

## benchmark

Inspect [automation ratios](benchmark.md). Add a verified reference to grade discovery.

```bash
infrawalk benchmark ./my-map
infrawalk benchmark ./my-map --reference ./verified-map --format json
```

## serve

Open a local viewer. With `--edit`, keep the full printed URL private. Bind edits to loopback.

```bash
infrawalk serve
infrawalk serve --edit --addr 127.0.0.1:4330
infrawalk serve --live connections.ndjson --live-ttl 60s
```

`--live` shows [observed connections](live.md) in World.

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
