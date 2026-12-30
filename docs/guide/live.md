# See live connections

The map shows what is configured. `--live` adds what was observed in the last minute, as a separate layer in **World**.
Resources stay where they are: an observation never adds, moves or saves anything.

```bash
infrawalk serve --live connections.ndjson
your-exporter | infrawalk serve --live -
```

Each line is one JSON object. A file is followed as it grows, including after log rotation.

```json
{"at":"2026-12-30T08:00:00Z","from":"demo-peer-validator-a","to":"demo-peer-seed-1","kind":"gossip","source":"node-log"}
```

| Field | Meaning |
| --- | --- |
| `at` | Required. When the connection was observed (RFC 3339). Lines older than the TTL are ignored. |
| `from`, `to` | Required. A resource's `id` or `kind.name`, such as `instance.validator-a`. |
| `kind`, `source` | Optional labels, up to 64 characters. |

Convert flow logs, mesh telemetry or node logs to this format yourself. infrawalk does not call your cloud for them.

## Try a gossip network

From a clone of the repository:

```bash
go run ./examples/p2p/simulate | go run ./cmd/infrawalk serve examples/p2p --live - --live-ttl 15s
```

Open **World** and press **Live**. All five peers are written in HCL. Validator D goes silent after ten seconds
and Validator C is only ever reached in one direction.

## Read the layer

- **Dashed line**: observed. It fades and disappears `--live-ttl` after the last observation (60 seconds by default).
  Solid lines are configured dependencies.
- **One direction only**: A → B was observed and B → A was not. It can point to asymmetric peering. A log that records
  only the side that opened the connection always looks like this.
- **No recent observation**: a resource seen earlier in this run without a current connection to another peer.
  It may be isolated, or its log may have stopped.
- **Peers not on the map**: connections with names that match no resource. Only their number reaches the browser.
  Write a peer in HCL to give it a place.

Impact, routes and map quality ignore observations. World draws up to 300 lines and the server keeps up to 20,000
connections in memory until it stops. The panel shows when a limit applies or lines cannot be read.
