# Connect an AI client

Open **AI** on the local viewer to copy a Codex or Claude Code command, or download MCP settings for Cursor
or Claude Desktop. Use a stable installed binary for a persistent setup. A `go run` executable can disappear
when the server stops. The connection covers the map directory and its work spaces.

## Read-only setup

From your map folder, choose one of these commands for **local inspection only**.

```bash
codex mcp add infrawalk -- infrawalk mcp --read-only "$PWD"
```

```bash
claude mcp add infrawalk -- infrawalk mcp --read-only "$PWD"
```

For a JSON client, merge this entry into the existing settings and substitute your absolute map path.

```json
{
  "mcpServers": {
    "infrawalk": {
      "command": "infrawalk",
      "args": ["mcp", "--read-only", "/absolute/path/to/my-map"]
    }
  }
}
```

Start a new client session and ask it to call `overview`. The read-only server exposes `overview`,
`list_resources`, `get_resource`, `list_spaces` and `validate`.

## Run in Docker

Build the image from a clone of this repository. It contains the read-only server and the fictional demo map.

```bash
docker build -t infrawalk .
```

Use `docker` as the client command with `run -i --rm infrawalk` as arguments. To inspect your own map, mount it
read-only.

```bash
docker run -i --rm -v "$PWD:/map:ro" infrawalk
```

## Allow edits and sync

To enable the full tool set, start the viewer with `--edit`, choose **Allow file edits and sync** in **AI**
and update the client configuration. The equivalent command is `infrawalk mcp /absolute/path/to/my-map`.
The MCP process has its own access mode, independent of an open browser tab.

| Full-access tools | What they do |
| --- | --- |
| `plan`, `sync` | Compare snapshots, optionally query providers, or refresh generated files |
| `annotate`, `add_note`, `connect` | Name and place resources, record context and explain connections |
| `upsert_block`, `remove_block`, `add_move` | Edit HCL blocks and legacy target moves |
| `new_space` | Create an independent design. Use `space` on supported edit tools to work in it. |

The full server also offers the `complete_map` prompt. Try it on a copy of the [demo](https://github.com/catchmeif404/infrawalk/tree/main/examples/demo)
with its fictional `app/` folder as context. Review the resulting file changes and run `infrawalk validate`.
