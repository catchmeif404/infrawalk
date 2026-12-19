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
