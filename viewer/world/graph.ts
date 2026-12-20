import type { Edge, Node } from '../src/types.ts';

type Nodes = ReadonlyMap<string, Node>;

// HTTP through a shared listener is only one path when its host agrees.
// An explicitly documented link without a host is a service-level assumption.
function compatible(up: Edge, down?: Edge) {
  if (!down || down.via !== 'alb_rule' || !down.hosts?.length) return true;
  if (!up.hosts?.length) return up.via !== 'env';
  return up.hosts.some((host) => down.hosts!.includes(host));
}

function runtime(edge: Edge) {
  return edge.change !== 'removed' && !['deploy', 'network_allow', 'dns', 'secret'].includes(edge.kind);
}

export function graph(nodes: Nodes, edges: Edge[]) {
  const incoming = new Map<string, Edge[]>(),
    outgoing = new Map<string, Edge[]>();
  function add(index: Map<string, Edge[]>, key: string, e: Edge) {
    if (!index.has(key)) index.set(key, []);
    index.get(key)!.push(e);
  }
  for (const e of edges) {
    if (!runtime(e) || !nodes.has(e.from) || !nodes.has(e.to)) continue;
    add(outgoing, e.from, e);
    add(incoming, e.to, e);
  }
  // A producer depends on its queue. A consumer also depends on the queue,
  // even though the message arrow points from the queue to that consumer.
  function impact(key: string) {
    const distance = new Map([[key, 0]]);
    const via = new Map<string, Edge>();
    const queue: [string, Edge?][] = [[key]];
    const listeners = new Set<Edge>();
    for (const [id, next] of queue) {
      const depth = distance.get(id)! + 1;
      const kind = nodes.get(id)?.kind;
      const candidates = [...(incoming.get(id) ?? [])];
      if (kind === 'queue') candidates.push(...(outgoing.get(id) ?? []).filter((e) => e.kind === 'queue'));
      for (const e of candidates) {
        const consumer = e.from === id;
        if (!consumer && e.kind === 'queue' && nodes.get(e.from)?.kind === 'queue') continue;
        if (kind === 'load_balancer' && !compatible(e, next)) continue;
        const other = consumer ? e.to : e.from;
        if (other === key) continue;
        if (!distance.has(other)) {
          distance.set(other, depth);
          via.set(other, e);
        } else if (nodes.get(other)?.kind !== 'load_balancer') continue;
        if (nodes.get(other)?.kind === 'load_balancer') {
          if (listeners.has(e)) continue;
          listeners.add(e);
        }
        queue.push([other, e]);
      }
    }
    distance.delete(key);
    return { distance, via };
  }
  // Prefer a long, continuous route from an entry point. Keep traversal bounded
  // for cyclic maps; an isolated node never falls back to an unrelated route.
  function flight(selected = '') {
    const sources = [...outgoing.keys()].filter((k) => !incoming.has(k));
    const reverse = !!selected && !outgoing.has(selected);
    const starts = selected ? [selected] : sources.length ? sources : [...outgoing.keys()];
    const pending = starts.map((key) => ({ key, route: [] as Edge[] }));
    const seen = new Set<Edge>();
    let best: Edge[] = [];
    for (const { key, route } of pending) {
      if (route.length > best.length) best = route;
      if (route.length >= 10) break;
      for (const e of (reverse ? incoming : outgoing).get(key) ?? []) {
        if (seen.has(e)) continue;
        const other = reverse ? e.from : e.to;
        if (key === other || route.some((x) => x.from === other || x.to === other)) continue;
        if (
          nodes.get(key)?.kind === 'load_balancer' &&
          route.length &&
          !(reverse ? compatible(e, route[0]) : compatible(route[route.length - 1], e))
        )
          continue;
        seen.add(e);
        pending.push({ key: other, route: reverse ? [e, ...route] : [...route, e] });
      }
    }
    return best;
  }
  return { impact, flight };
}
