# Try the demo

You need Git and Go 1.27.5 or later. The Go binary includes the viewer. The example uses local, fictional data
and runs without cloud credentials, GitHub CLI or an AI client.

```bash
git clone https://github.com/catchmeif404/infrawalk.git
cd infrawalk
go run ./cmd/infrawalk serve examples/demo
```

Open the URL printed in the terminal. The default is `http://127.0.0.1:4310`. The sample includes a simulated
Cloudflare Queues permission warning to show how a partial sync looks.

## Trace an order

1. Press `/`, type **Store API**, and press Enter.
2. Click **Order queue** in the right panel. The API publishes orders and **Order worker** consumes them.
3. Click **Compare**. Look for **Order worker** moving from **Core cluster** to **Batch cluster**.

![Order worker moves to Batch cluster](../images/compare-en.png)

## Install the CLI

Stop the server with Ctrl+C.

From the repository root, install the CLI and the three collector plugins. Add your Go bin directory
(`GOBIN`, usually `$HOME/go/bin`) to your `PATH`.

```bash
go install ./cmd/...
infrawalk --version
```

Choose a [data source](sources.md) or [practice editing a copy](spaces.md).
