<p align="center">
  <img src="docs/images/hero-en.png" width="100%" alt="infrawalk — Walk through your cloud infrastructure.">
</p>

<p align="center">
  <a href="https://catchmeif404.com/infrawalk/"><strong>Live demo</strong></a> ·
  <a href="#try-the-demo"><strong>Quick start</strong></a> ·
  <a href="#map-your-infrastructure">Connect your cloud</a> ·
  <a href="#benchmark">Benchmark</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="docs/guide/cli.md">CLI</a> ·
  <a href="README.ko.md">한국어</a>
</p>

<p align="center">
  <a href="https://github.com/catchmeif404/infrawalk/releases/latest"><img alt="GitHub release" src="https://img.shields.io/github/v/release/catchmeif404/infrawalk?style=flat-square"></a>
  <a href="LICENSE"><img alt="Apache 2.0" src="https://img.shields.io/badge/License-Apache_2.0-2F6BEB?style=flat-square"></a>
  <a href="go.mod"><img alt="Go 1.27.5+" src="https://img.shields.io/badge/Go-1.27.5%2B-1B2430?style=flat-square"></a>
  <a href="docs/LANGUAGE.md"><img alt="HCL" src="https://img.shields.io/badge/Maps-HCL-1B2430?style=flat-square"></a>
  <a href="docs/guide/mcp.md"><img alt="MCP" src="https://img.shields.io/badge/MCP-supported-2F6BEB?style=flat-square"></a>
</p>

**One local 3D map for AWS, Cloudflare, Supabase and Railway**

[**Explore the 3D demo in your browser →**](https://catchmeif404.com/infrawalk/) · [Install locally](#try-the-demo)

Follow a Cloudflare Pages site to its API on AWS. Bring in Supabase and Railway resources, inspect the evidence behind each connection and add any missing links in HCL.

**Your map stays on your machine by default.** infrawalk stores map files locally and runs the viewer on localhost. It never uploads your map to an infrawalk server. [When data leaves your machine](#security-and-privacy)

![Explore nested network spaces in World, check queue impact and compare maps](docs/images/walk-en.gif)

[View a still image](docs/images/compare-en.png) · [Explore the demo files](examples/demo)

## Try the demo

**In your browser** · [Open the fictional store](https://catchmeif404.com/infrawalk/) and follow **Store API → Order queue → Compare**. Which cluster does Order worker move to? No login or cloud credentials required. The web demo only displays sample data and uses Cloudflare Web Analytics for site traffic. Install locally to explore your own infrastructure.

**Homebrew · macOS and Linux**

```bash
brew install catchmeif404/tap/infrawalk
infrawalk demo
```

**Windows, macOS or Linux** · [Download a release](https://github.com/catchmeif404/infrawalk/releases/latest), extract all four executables together and add their folder to your PATH. Run `infrawalk demo` (or `.\infrawalk.exe demo` in PowerShell from the extracted folder).

**Go 1.27.5+** · Install the CLI and all three plugins with `go install github.com/catchmeif404/infrawalk/cmd/...@latest`. Add your Go bin directory to your PATH.

The demo opens your browser on a free loopback port. It uses fictional data and needs no cloud credentials. For a terminal-only session, use `infrawalk demo --no-open` and open the printed URL. The Cloudflare Queues warning simulates a partial sync.

### Can you find the worker’s new cluster?

1. Press `/`, search for **Store API** and press Enter.
2. Select **Order queue** in the right panel. Hover over the connections. Which one came from a variable, and which one did a developer record?
3. Select **Compare**. Find **Order worker** under **Moved**.

> **Can’t see Compare on a small screen?** Close the right panel with ×, collapse the work space list on the left, then select **Compare**. The change list opens automatically.

<details>
<summary>Check your answer</summary>

Store API references the queue through [ORDERS_QUEUE_URL](examples/demo/observed/111122223333.ap-northeast-2.iw#L236-L242). A developer [recorded the worker’s dependency](examples/demo/store.iw#L114-L120) in HCL. The proposal moves the worker from **Core cluster** to **Batch cluster**.

</details>

**Try your own map.** [Connect one provider](docs/guide/sources.md) in a test environment you control. Check one dependency you already know.

[Tell us where you got stuck on GitHub Discussions](https://github.com/catchmeif404/infrawalk/discussions/45) or [report a bug](https://github.com/catchmeif404/infrawalk/issues/new?template=bug.yml). Just tell us which step worked or where you got stuck. Keep real maps, screenshots and logs private.

## From a running system to a proposed change

### Explore World

[Open World](https://catchmeif404.com/infrawalk/world/) and enter **Main VPC**. Use **Layers** to separate subnets and clusters. Select [Order queue](https://catchmeif404.com/infrawalk/world/#sel=queue.orders&impact=1) to see direct and indirect dependents. The result estimates possible impact from configuration. It cannot confirm an outage. Switch to **Map** to edit a local design or compare work spaces.

### Watch live connections

New in v0.3.0. Pass runtime observations to `infrawalk serve --live`, open **World** and press **Live**. Resources stay where your map puts them. Observed connections appear as dashed lines and fade out 60 seconds after they were last seen. The panel lists peers with no recent observation and links seen in one direction only.

![Dashed live connections between fictional validators, with one quiet peer and one one-way link](docs/images/live-en.png)

Convert your node logs, flow logs or mesh telemetry to one JSON object per line. infrawalk does not collect them for you. From a clone of this repository, try a simulated gossip network:

```bash
go run ./examples/p2p/simulate | go run ./cmd/infrawalk serve examples/p2p --live - --live-ttl 15s
```

[Input format and how to read the layer](docs/guide/live.md)

### Follow a dependency

Select **Store API** to see its database, cache and queue. Select **Order queue** to see its producer and consumer.
Hover over a connection to check whether it comes from an endpoint, a routing rule or a note.
You can also follow a Cloudflare Pages API host through an AWS load balancer rule to an ECS service.
[How to read a connection](docs/guide/explore.md)

### Edit a copy and compare

Run `infrawalk serve --edit` in your map folder. Open the full URL, press `E` and choose
**+ Work space → Copy the current map**. Drag a service into a cluster or move an existing worker.
[Practice on a disposable copy](docs/guide/spaces.md)

| Add a service to Core cluster | Compare the demo proposal |
| --- | --- |
| ![Drag a service from the palette](docs/images/edit-en.gif) | ![Three additions, one removal and one move](docs/images/compare-en.png) |

### Share a map or ask an AI client

| [GitHub](docs/guide/github.md) | [MCP](docs/guide/mcp.md) |
| --- | --- |
| Review changes in a private repository. Open an earlier revision as a local copy. | Connect a client in read-only mode and ask which services depend on a queue. |
| ![Example map history with fictional commits](docs/images/en-github.png) | ![Read-only Codex setup for a sample path](docs/images/en-mcp.png) |

The screenshots use sample history and paths. For a one-off review, [export a PNG or a read-only JSON snapshot](docs/guide/export.md).

## How it works

![Read-only collectors write local HCL snapshots for the viewer, GitHub and MCP](docs/images/flow-en.png)

Each provider writes a snapshot under `observed/`. Add names, notes and verified connections in your own
`*.iw` files. They survive the next sync. A work space holds a separate design you can compare with the current map.

| Provider | What you can explore |
| --- | --- |
| [AWS](docs/guide/aws.md) | VPCs, subnets, load balancers, ECS services, databases and queues |
| [Cloudflare](docs/PLUGINS.md#cloudflare) | Pages, Workers, DNS and bindings to storage and queues |
| [Supabase](docs/PLUGINS.md#supabase) | Projects, Postgres databases, Edge Functions and buckets |
| [Railway](docs/PLUGINS.md#railway) | Services, domains, deployments, databases and caches |

## Map your infrastructure

Stop the demo with Ctrl+C. Check the installed version with `infrawalk --version`.

Keep real maps outside this checkout.

Start with [a service and database in HCL](docs/LANGUAGE.md), [Railway CLI](docs/guide/sources.md#map-a-railway-account) or a read-only AWS profile.

### Sync AWS

Replace the profile and region with yours. Run these commands from a directory outside the source tree.

```bash
infrawalk init my-map
cd my-map
infrawalk connect aws --profile my-readonly --region ap-northeast-2
infrawalk sync
infrawalk serve
```

`connect aws` writes local configuration. `sync` reads AWS and refreshes generated files in `observed/`.
Your names, notes and connections stay in separate `*.iw` files. For example, this block records why the
demo worker depends on its queue. Both endpoints are defined in [store.iw](examples/demo/store.iw).

```hcl
connection "worker_reads_orders" {
  from = queue.orders
  to   = service.worker
  kind = "queue"
  via  = "manual"
  note = "The worker polls the queue."
}
```

[Inspect a local config file](docs/guide/cli.md#infer) to find additional DB and S3 connection candidates without running the application. In Map, select **Quality** to review automation ratios and missing reads.

## Benchmark

**Worked example, not a production accuracy claim.** The [fictional candidate](examples/benchmark/candidate) deliberately includes incorrect links, a misplaced cache and a partial read. Against the [reference](examples/benchmark/reference), seven connections match, two are extra and one is missing. The candidate’s manual corrections are excluded from scoring.

| Metric | Example result | Calculation |
| --- | ---: | ---: |
| Resource coverage | **84.6%** | 11/13 |
| Connection precision | **77.8%** | 7/9 |
| Connection recall | **87.5%** | 7/8 |
| Connection F1 | **82.4%** | 14/17 |
| Placement accuracy | **90.0%** | 9/10 |
| Impact F1 | **92.9%** | 26/28 |

Run this from the repository root with Go 1.27.5 or later.

```bash
go run ./cmd/infrawalk benchmark examples/benchmark/candidate --reference examples/benchmark/reference
```

See [scoring rules and baseline comparisons](docs/guide/benchmark.md). Without an independent reference, the CLI reports automation ratios only.

## Security and privacy

- **Read-only cloud access.** Edits change local map files. Deploy changes through your usual tools.
- **Cloud sync.** `sync` and `plan --refresh` contact the providers you configure. After installation, you can explore a saved map or the demo offline.
- **Sharing.** A GitHub push uploads map files, including collected data and work spaces, to the selected repository. An MCP client may forward map data to its model provider, even in read-only mode.
- **Local access.** Keep the default loopback address. Binding the viewer to a network interface can expose the map to other devices. Review exported files for internal hostnames, resource IDs and notes before sharing.
- **Secret references.** Collectors use secret names and references. Keep credentials out of HCL. A database address stored only in a secret may leave a gap in the map.
- **Connection evidence.** Security groups and NAT rules show permitted paths. Verify actual traffic with runtime telemetry, which you can overlay with `--live`. Observations stay in memory and are never written to the map.

## Documentation

[User guide](docs/README.md) · [HCL reference](docs/LANGUAGE.md) · [AWS accuracy](docs/aws/README.md) · [Build a plugin](docs/PLUGINS.md#protocol-version-1) · [Troubleshooting](docs/guide/troubleshooting.md)

Early development. [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md)

---

<p align="center"><strong>infrawalk</strong> · <a href="https://github.com/catchmeif404">catchmeif404</a> · <a href="LICENSE">Apache 2.0</a></p>
