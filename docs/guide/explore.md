# Walk the map

Run `infrawalk serve` in the map directory and open the printed address. If the default port is busy,
the server tries a free port. Use `infrawalk serve --addr 127.0.0.1:4330` to request a specific port.

- Select a box in **Explorer** to enter it. Each subnet sits inside its VPC. Shared resources appear once,
  with links to their configured subnets. **Account-wide** also holds resources with unresolved VPC placement.
- Press `/` to search by name, ID, image, role or secret name. Use ↑/↓ and Enter to select. Esc clears
  the search or selection, then goes up one level. `T` cycles through maps.
- Follow **Store API → Order queue → Order worker** in the demo. The variable and the manual note
  provide different evidence for the two links. Hover a connection row to see its evidence.
- Expand a connection type to see the list. Untick it to hide that type on the map. **DNS** controls
  record nodes separately. Selecting a hidden domain from search or the panel reveals the DNS layer.

## Interpret a connection

| What you see | What supports it |
| --- | --- |
| Website → load balancer → ECS | A configured API host matches a known endpoint and a listener's host rule. Select ECS to trace back to matching callers. |
| Service → database or cache | An endpoint, an RDS-managed secret reference or a manual connection. A custom secret can hide the endpoint. |
| Image repository → service | An image in a task definition. A deployment can also be linked from a local workflow. |
| Network access | A security group or NAT rule allows traffic. Enable this layer separately. |

These are configuration and annotation records. Use runtime telemetry to check actual traffic.
See [AWS accuracy](../aws/README.md#keeping-connections-accurate) and [cross-provider matching](../PLUGINS.md#across-providers).

## World preview

Select **World** in Map's top bar while viewing a local map. Return to **Map** to edit HCL.
World reads the current map or selected work space when opened. Reload after external changes.
Imported JSON stays in Map. World hides DNS records and permission-only lines.

- Double-click a space or choose one in **Places**. The roof opens and nearby floors become outlines. Press Esc to clear a selection or move up. **Layers** separates nested spaces.
- Drag to orbit, wheel to zoom, right-drag to pan, or move with WASD and Q/E. Zooming out simplifies icons and groups connections between spaces. A multiplier counts links sharing a boundary pair.
- **Fly route** follows one chain of up to ten runtime links. Select a node to start there, or a terminal node to see a path leading to it. The pulses illustrate configured directions, not measured traffic.

### Check impact

Select **Order queue** in the demo, then **Check impact**. Producers and consumers can both depend on the queue.
Red marks a direct dependent. Amber marks a dependent reached through other resources.
The list shows one dependency step per affected resource. A missing line means there is no recorded path.
The estimate excludes deployment, DNS, secret references, removed links and network permissions.
Shared listener rules are matched against known hostnames. A manual link without host information can overestimate reach.
Check failover, retries and actual traffic before making an operational decision.
