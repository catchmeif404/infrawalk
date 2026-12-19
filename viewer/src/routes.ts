import type { Edge, Scene } from './types.ts';

interface Route {
  host: string;
  endpoint: Edge;
  dns: Edge[];
  forwards: Edge[];
}

// Keep the host constraint when crossing a shared load balancer. Without a
// matching rule the known path ends at the endpoint.
export function apiRoutes(scene: Scene, website: string): Route[] {
  const endpoints = scene.edges.filter(e => e.from === website && e.via === 'env' && e.kind === 'http' && e.hosts?.length);
  if (!endpoints.length) return [];
  const records = new Map<string, string>();
  for (const n of scene.nodes) {
    if (n.kind !== 'dns_record') continue;
    const record = n.details.find(d => d.label === 'record')?.value;
    if (record) records.set(n.key, record.toLowerCase().replace(/\.$/, ''));
  }
  const paths: Route[] = [];
  for (const endpoint of endpoints) {
    const outgoing = scene.edges.filter(e => e.from === endpoint.to && e.via === 'alb_rule');
    const incoming = scene.edges.filter(e => e.to === endpoint.to && e.kind === 'dns');
    for (const host of new Set(endpoint.hosts)) {
      const dns = incoming.filter(e => records.get(e.from) === host);
      const forwards = outgoing.filter(e => e.hosts?.includes(host));
      paths.push({ host, endpoint, dns, forwards });
    }
  }
  return paths;
}

export interface WebsitePath {
  website: string;
  host: string;
  balancer?: string;
}

// Reverse only the selected service's own rules. A caller must never become
// a new forward traversal root: the same site can call several other APIs.
function traceWebsites(scene: Scene, key: string, hidden: Set<string>, highlighted: Set<Edge>): WebsitePath[] {
  if (hidden.has('http')) return [];
  const websites = new Set(scene.nodes.filter(n => n.kind === 'website' && n.change !== 'removed').map(n => n.key));
  const hosts = new Map<string, Set<string>>();
  for (const edge of highlighted) {
    if (edge.to !== key || edge.via !== 'alb_rule' || edge.change === 'removed') continue;
    if (!hosts.has(edge.from)) hosts.set(edge.from, new Set());
    for (const host of edge.hosts ?? []) hosts.get(edge.from)!.add(host);
  }

  const callers = new Map<string, WebsitePath>();
  const matched = new Set<string>();
  for (const edge of scene.edges) {
    if (edge.change === 'removed' || edge.kind !== 'http' || !websites.has(edge.from)) continue;
    const direct = edge.to === key;
    const host = edge.hosts?.find(h => direct || hosts.get(edge.to)?.has(h));
    if (!direct && !host) continue;
    highlighted.add(edge);
    callers.set(edge.from, { website: edge.from, host: host ?? '', balancer: direct ? undefined : edge.to });
    for (const h of edge.hosts ?? []) {
      if (hosts.get(edge.to)?.has(h)) matched.add(edge.to + '\0' + h);
    }
  }
  if (!callers.size) return [];
  const records = new Map(scene.nodes.filter(n => n.kind === 'dns_record').map(n =>
    [n.key, n.details.find(d => d.label === 'record')?.value.toLowerCase().replace(/\.$/, '')]));
  for (const edge of scene.edges) {
    if (edge.change === 'removed' || hidden.has(edge.kind)) continue;
    const record = records.get(edge.from);
    if (record && (callers.has(edge.to) || matched.has(edge.to + '\0' + record))) highlighted.add(edge);
  }
  return [...callers.values()];
}

// Traverse calls in their forward direction. Incoming deployments are provenance,
// never a reason to follow the same registry into unrelated services.
export function traceSelection(scene: Scene, key: string, hidden: Set<string>) {
  const highlighted = new Set<Edge>();
  const downstream = new Set<Edge>();
  const permissions = new Set<Edge>();
  const trace = { highlighted, downstream, permissions, websites: [] as WebsitePath[] };
  if (!key) return trace;

  const nodes = new Map(scene.nodes.map(n => [n.key, n]));
  const outgoing = new Map<string, Edge[]>();
  const deployments = new Map<string, Edge[]>();
  for (const edge of scene.edges) {
    if (edge.from === key || edge.to === key) {
      if (!hidden.has(edge.kind)) highlighted.add(edge);
    }
    if (edge.change === 'removed') continue;
    if (edge.kind !== 'network_allow' && hidden.has(edge.kind)) continue;
    const deploy = edge.kind === 'deploy';
    const index = deploy ? deployments : outgoing;
    const id = deploy ? edge.to : edge.from;
    if (!index.has(id)) index.set(id, []);
    index.get(id)!.push(edge);
  }

  if (nodes.get(key)?.kind === 'service') {
    trace.websites = traceWebsites(scene, key, hidden, highlighted);
  }
  const visited = new Set<string>();
  const provenance = new Set<string>();
  const pending = [key];
  for (const id of pending) {
    if (visited.has(id)) continue;
    visited.add(id);
    const node = nodes.get(id);
    const kind = node?.kind;
    const sources = [id];
    for (const target of sources) {
      if (provenance.has(target)) continue;
      provenance.add(target);
      for (const edge of deployments.get(target) ?? []) {
        highlighted.add(edge);
        if (edge.to !== key) downstream.add(edge);
        sources.push(edge.from);
      }
    }
    if (id !== key) {
      if (kind !== 'service' && kind !== 'function' && kind !== 'queue' && kind !== 'website') continue;
    }
    const paths = id === key || kind === 'website' ? apiRoutes(scene, id) : [];
    for (const edge of outgoing.get(id) ?? []) {
      if (edge.kind === 'network_allow') {
        if (id !== key) permissions.add(edge);
        if (!hidden.has(edge.kind)) highlighted.add(edge);
        continue;
      }
      highlighted.add(edge);
      if (id !== key) downstream.add(edge);
      if (paths.some(path => path.endpoint === edge)) continue;
      if (nodes.get(edge.to)?.kind !== 'load_balancer') {
        pending.push(edge.to);
        continue;
      }
      // A selected DNS record can also identify a listener host directly.
      if (node?.kind !== 'dns_record') continue;
      const host = node.details.find(d => d.label === 'record')?.value.toLowerCase().replace(/\.$/, '');
      if (!host) continue;
      for (const forward of outgoing.get(edge.to) ?? []) {
        if (forward.via !== 'alb_rule' || !forward.hosts?.includes(host)) continue;
        highlighted.add(forward);
        pending.push(forward.to);
      }
    }
    for (const path of paths) {
      if (!highlighted.has(path.endpoint) || path.endpoint.change === 'removed') continue;
      if (nodes.get(path.endpoint.to)?.kind !== 'load_balancer') pending.push(path.endpoint.to);
      for (const edge of [...path.dns, ...path.forwards]) {
        if (hidden.has(edge.kind) || edge.change === 'removed') continue;
        highlighted.add(edge);
        if (edge.via === 'alb_rule') pending.push(edge.to);
      }
    }
  }
  return trace;
}

export function selectedEdges(scene: Scene, key: string, hidden: Set<string>): Set<Edge> {
  return traceSelection(scene, key, hidden).highlighted;
}
