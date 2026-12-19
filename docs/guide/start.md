# Try the demo

[Open the read-only browser demo](https://catchmeif404.com/infrawalk/) and select **Store API → Order queue → Compare**. [Share feedback](https://github.com/catchmeif404/infrawalk/discussions/45). To use your own data, install the CLI below.

**Homebrew · macOS and Linux**

```bash
brew install catchmeif404/tap/infrawalk
infrawalk demo
```

**Windows, macOS or Linux** · [Download a release](https://github.com/catchmeif404/infrawalk/releases/latest), extract all four executables together and add their folder to your PATH. Run `infrawalk demo` (or `.\infrawalk.exe demo` in PowerShell from the extracted folder).

**Go 1.27.5+** · Install the CLI and all three plugins with `go install github.com/catchmeif404/infrawalk/cmd/...@latest`. Add your Go bin directory to your PATH.

The demo opens your browser on a free loopback port. It uses fictional data and needs no cloud credentials. For a terminal-only session, use `infrawalk demo --no-open` and open the printed URL. The Cloudflare Queues warning simulates a partial sync.

## Trace an order

1. Press `/`, type **Store API**, and press Enter.
2. Click **Order queue** in the right panel. The API publishes orders and **Order worker** consumes them.
3. Click **Compare**. Look for **Order worker** moving from **Core cluster** to **Batch cluster**.

> **Can’t see Compare on a small screen?** Close the right panel with ×, collapse the work space list on the left, then select **Compare**. The change list opens automatically.

![Order worker moves to Batch cluster](../images/compare-en.png)

## Install the CLI

Stop the server with Ctrl+C.

If you prefer to build from source, use Git and Go 1.27.5 or later.

```bash
git clone https://github.com/catchmeif404/infrawalk.git
cd infrawalk
go install ./cmd/...
infrawalk --version
```

Choose a [data source](sources.md) or [practice editing a copy](spaces.md).
