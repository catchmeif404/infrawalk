# Changelog

## Unreleased (0.1.0)

First version.

- HCL language: infrawalk blocks on HCL syntax (`*.iw.hcl`), with errors that point at file, line and column.
- `validate`: syntax, schema, references, parent boxes, targets and secret values.
- `sync`: read-only AWS collector (VPC, subnets, NAT, security groups, ECS, ALB, RDS, ElastiCache, S3, Route 53,
  IAM roles) with inferred connections; SSO profiles locally, GitHub Actions OIDC in CI.
- `plan`: hand-written files and AWS now against the last sync; exit code 2 on changes.
- `serve`: read-only 3D box-in-box viewer with panels, targets, search, English and Korean.
- `mcp`: MCP server to read the map, run plan and sync, and edit hand-written files safely.
- AWS inventory: every other resource is listed (Resource Explorer, or the tagging API when it is off) as
  `function`, `queue`, `database` or the new kind `resource`; people or an AI over MCP (`annotate` with `in`)
  place them, and a parent written by hand wins over the synced one.
- Connections from AWS configuration: Lambda (VPC placement, triggers), API Gateway integrations, CloudFront origins,
  and ECS/Lambda environment variables whose values name a known resource (evidence is the variable name only).
- Viewer: "Open in AWS / Railway / Supabase / Cloudflare" and "Copy ID" on every resource and box with an ID;
  console addresses are built from the ID (region from the resource or its nearest box) and covered by `npm test`.
- Viewer: redesigned right panel (docs/PANEL.md): one frame for the map, a box and a resource; a "Check" list
  (failed deployments, partial syncs, resources only listed), boxes and resources inside, connections split into
  calls / called by with kind chips and plain-word evidence, key facts per kind in plain words, access, and all
  details folded away.
- Viewer: selecting a resource frames it with all its connections, fades everything else and tags each line with
  its kind.
- First real AWS account run (about 200 resources, about 10 s): EC2 instances (new kind `instance`) and
  ElastiCache Serverless are read in depth, so they sit in their VPC, link by security group and match environment
  values; Route 53 records are titled by name; clearer warnings; Elastic Beanstalk templates are left out.
- `serve --edit` (docs/EDIT.md, stage 1): `POST /api/edit` changes hand-written files through the same operations as
  the MCP tools (title, system, place, unplace, note, connect, remove, move in a target), only on a loopback address,
  with a token per run, Host and Origin checks, a 64 KB limit and a file version check (409 when files changed).
  On loopback the server refuses other Host headers for reads too.
- Viewer edit mode: a palette of parts (account, VPC, cluster, service, function, database, cache, queue, bucket,
  load balancer, outside service) to drag onto a box; while dragging, boxes that can hold the kind glow, the landing
  box is marked and a hint says where it goes or why it cannot. Resources drag by their label too. A new part is
  selected with its name field ready; boxes (VPC, cluster, account) are renamed in their panel. Korean titles name
  blocks after their kind.
- Viewer: a left panel lists the current map and the work spaces (with what each changes against the current map),
  old targets below, and "+ Work space" in edit mode; it folds to an icon rail. Adding works with a resource selected
  (next to it, in its box) and in the current map; the add form offers only kinds the box can hold.
- Work spaces (docs/SPACES.md): independent copies of the map in `spaces/<name>/` (copied from the current map, from a
  target, or empty) where anything can change; the viewer compares a copied space with the current map (added,
  removed, moved), `infrawalk space list|new`, `validate` checks spaces, MCP `list_spaces`, `new_space` and a `space`
  argument on the edit tools, edit mode `+ Work space`, add, remove with what points at it, rename, delete, undo.
  Targets become work spaces (the demo's did); `target` blocks still load. `infrawalk {}` takes `title`,
  `description` and `based_on`.
- Viewer design (docs/BRAND.md): catchmeif404 brand colours (navy #1B2430, blue #2F6BEB) as tokens, a navy top bar
  with the infrawalk mark, neutral boxes with mono kind tags, one matched palette for resources and connections, a
  fading dot-grid floor, Outfit and JetBrains Mono (OFL, bundled), a one-line warning, one size scale for buttons,
  chips and inputs, a loading state, and a test that keeps colours inside the tokens.
- Edits (viewer and MCP) change only the block they touch: the rest of the file keeps its bytes instead of being
  realigned, so `git diff` shows the edit alone.
- Viewer edit mode, stage 4 (plans): **+ Plan** creates a target from a title; in a target, dragging writes a `move`,
  a selected box offers to add a resource or box, the + draws a connection inside the plan, a resource can be removed
  in the plan, and the panel summarises the plan (added, removed, moved, with old → new box) with a button per change
  to take it back out (`new_target`, `plan_remove`, `plan_add`, `plan_undo`; `connect` and `move` take a target).
  Read-only viewers get the same plan summary.
- Viewer edit mode, stage 3: drag the + above a selected resource onto another resource, pick the kind and add the
  evidence to write a connection (`via = "manual"`); hand-written connections get a remove button in the panel. New
  blocks list `from`, `to`, `kind`, `via` first (MCP `connect` too).
- Viewer edit mode (docs/EDIT.md, stage 2) with `serve --edit`: an Edit button (`E`), name and system fields and notes
  in the panel, drag a resource onto a box to place it, a "saved to <file>" notice with undo (⌘Z, server-side, refused
  if the file changed since), and the list of hand-written files changed in this run. The token moves from the
  address to sessionStorage. In edit mode reading the map needs the token too, and an edit is not written when the
  file changed on disk while it was being made.
- Viewer first view (docs/MAP.md): the whole map bundles connections between accounts and VPCs, top-level boxes stand
  further apart, icons are larger when the camera is far out, the map refits when the window changes size and leaves
  room for box labels, and picking a search result or pressing Esc clears the search.
- Viewer on big maps: icons are shared templates with merged parts, shadows are drawn once per build, the scene is
  drawn only when something changes, and above 150 connections lines are bundled per box with a count (a hovered or
  selected resource still shows its own). On a 1,376-resource, 1,600-connection map: 40 ms → 11–17 ms per frame,
  559 MB → 120 MB. Boxes with many resources use a square grid instead of one long row.
- Viewer: box summary and connections listed by kind with show/hide, hover highlights a resource's connections, and
  routes/URLs as links.
- Partial syncs are visible: what a source skipped is written as `sync_status` in `observed/<account>.sync.iw`;
  `validate` warns, the viewer shows a banner and an "incomplete" badge, MCP `overview` lists it.
- MCP prompt `complete_map` and the `listed_only` filter: an AI names, places and connects the resources sync only
  listed, from application config, IaC and docs, and notes what it could not settle. Demo app in `examples/demo/app`.
- Collector plugins: executables named `infrawalk-plugin-<type>` read `source "<type>"` blocks (protocol and rules
  in `docs/PLUGINS.md`, Go SDK in `plugin/`); tokens stay in environment variables (`token_env`).
- Provider-neutral kinds for plugins: `project`, `function`, `kv`, `queue`, `account.provider`; resources can be
  placed in a VPC, a project or an account.
- `infrawalk-plugin-cloudflare`: DNS, Workers (routes, custom domains, bindings), Pages, D1, R2, KV, Queues.
- `infrawalk-plugin-supabase`: projects, Postgres, Edge Functions, Storage buckets.
- `infrawalk-plugin-railway`: projects, services, databases and caches by image, domains, buckets.
- Connections across providers by host name (a DNS record to the service or function with that domain).
- `aws_id` is now `id`: it links a hand-written block to a synced resource of any provider.
- `infrawalk plugins`: installed plugins and whether every source can run.
