<div class="eyebrow">INFRAWALK / DOCS</div>

# Map your clouds locally

Follow a Cloudflare Pages site to its API on AWS. Bring in Supabase and Railway resources, inspect the evidence behind each connection and add any missing links in HCL.

**Your map stays on your machine by default.** infrawalk stores map files locally and runs the viewer on localhost. It never uploads your map to an infrawalk server.

[Try World](https://catchmeif404.com/infrawalk/world/) · [Inspect queue impact](https://catchmeif404.com/infrawalk/world/#sel=queue.orders&impact=1) · [Reproduce the benchmark](guide/benchmark.md)

<div class="paths">
  <a href="./guide/start.html"><strong>Run the demo</strong>Explore a fictional store without credentials.</a>
  <a href="./guide/sources.html"><strong>Build a map</strong>Start with HCL or read a cloud account.</a>
  <a href="./guide/explore.html"><strong>Trace connections</strong>Check the evidence behind a dependency.</a>
  <a href="./guide/spaces.html"><strong>Compare designs</strong>Move resources in a copy and review changes.</a>
</div>

## Read the map

Boxes show where resources live. Lines represent configuration or notes. A network rule tells you what traffic is allowed. Verify actual traffic separately.

![Compare the two clusters](images/compare-en.png)

## When data leaves your machine

- **Cloud sync.** `sync` and `plan --refresh` contact the providers you configure. After installation, you can explore a saved map or the demo offline.
- **Sharing.** A GitHub push uploads map files, including collected data and work spaces, to the selected repository. An MCP client may forward map data to its model provider, even in read-only mode.
- **Local access.** Keep the default loopback address. Binding the viewer to a network interface can expose the map to other devices. Review exported files for internal hostnames, resource IDs and notes before sharing.

Use [PNG or JSON](guide/export.md) for a review, [GitHub](guide/github.md) for editable files, or [MCP](guide/mcp.md) to let an AI client inspect a local map.
