# Write an infrawalk map

[한국어](LANGUAGE.ko.md)

infrawalk map files use HCL syntax and end in `.iw`. Use blocks such as `project`, `service`, and `connection` to describe infrastructure. The files describe a map. Viewing the map or syncing a source leaves the cloud resources untouched.

Existing `.iw.hcl` files still load. If you rename a hand-written file, move it to its new name so each block exists only once. On the next successful sync, the collector replaces its generated legacy snapshots with `.iw` files.

## Write your first map

Run `infrawalk init my-map` and append the following blocks to `my-map/infrawalk.iw`. This example works with no cloud account or credentials.

```hcl
project "shop" {
  title = "Shop"
}

service "api" {
  title   = "Shop API"
  project = project.shop
}

database "orders" {
  title   = "Orders DB"
  project = project.shop
  engine  = "postgres"
}

connection "api-to-orders" {
  from = service.api
  to   = database.orders
  kind = "sql"
}
```

Run these from the parent directory, then open the URL printed by `serve`.

```bash
infrawalk validate my-map
infrawalk serve my-map
```

## Read and split the blocks

- `service "api"` declares the block type and its label. `title` is the name the viewer displays.
- `project.shop` and `service.api` are unquoted references in the form `type.label`. Use quotes for text such as `"Shop API"`.
- A parent reference such as `project = project.shop` places the resource inside that project. The `from` and `to` fields on a connection describe the direction of traffic or a dependency.
- infrawalk reads the `*.iw` files directly inside the map folder together. You can put settings and resources in `infrawalk.iw` and move the connection block to `connections.iw`. Keep each block in one place.

## Add names and connections to synced resources

A `source` block tells `infrawalk sync` what to read. Use [the Railway starter](../README.md#map-a-railway-account), [AWS setup](aws/README.md), or [collector configuration](PLUGINS.md). The config can refer to a local login, profile, or token environment variable name. Supply credentials through that method.

Generated snapshots live in `observed/`. Keep your edits in files in the map folder so they persist across syncs. To add a label or override the display title of an observed resource, copy its quoted block label from the snapshot into an `id` attribute in a block **of the same type**. For connection endpoints, you can use either an unquoted local reference or a quoted observed ID.

This separate example uses the fake Railway snapshot in [examples/demo/observed](../examples/demo/observed). If trying it on your map, substitute the IDs from your own snapshot.

```hcl
service "search" {
  id    = "railway:project/prj-0001/service/svc-search"
  title = "Search API"
}

connection "search-to-db" {
  from = service.search
  to   = "railway:project/prj-0001/service/svc-pg"
  kind = "sql"
  via  = "manual"
}
```

## Group resources and describe a proposed change

Append the next example to the first map. To group the API under Commerce in the viewer, add `system = system.commerce` inside the existing `service "api"` block. A `note` adds context to a resource. A `target` overlays a proposed map on the current map; it still loads, but new designs belong in work spaces (`infrawalk space new "<title>"`, docs/SPACES.md), and the viewer turns a target into one with a button.

```hcl
system "commerce" {
  title = "Commerce"
  color = "#2F6BEB"
}

note "orders-owner" {
  on   = database.orders
  text = "The commerce team maintains this database."
}

target "add-cache" {
  title = "Add an API cache"

  cache "sessions" {
    title   = "Session cache"
    project = project.shop
    engine  = "redis"
  }

  connection "api-to-cache" {
    from = service.api
    to   = cache.sessions
    kind = "cache"
  }
}
```

For more examples, see [the demo maps](../examples/demo). Once your MCP client is connected to the map folder, you can also ask it to add a connection, explain its evidence, and run validation.
