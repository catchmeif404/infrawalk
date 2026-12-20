import { layout, withoutDNS } from '../src/layout.ts';
import { graph } from './graph.ts';
import type { Scene } from '../src/types.ts';

export const providers: Record<string, string> = {
  aws: 'AWS',
  cloudflare: 'Cloudflare',
  railway: 'Railway',
  supabase: 'Supabase',
};

export function makeWorld(source: Scene) {
  const scene = { ...withoutDNS(source) };
  // Detached resources in hand-written maps still need a floor.
  const ids = new Set(scene.boxes.map((b) => b.id));
  if (scene.nodes.some((n) => !n.hidden && !ids.has(n.box))) {
    let id = 'unassigned';
    while (ids.has(id)) id += '_';
    scene.boxes = [...scene.boxes, { id, kind: 'outside', title: 'Unassigned' }];
    scene.nodes = scene.nodes.map((n) => (ids.has(n.box) ? n : { ...n, box: id }));
  }
  const plan = layout(scene);
  const boxes = new Map(scene.boxes.map((b) => [b.id, b]));
  const nodes = new Map(scene.nodes.filter((n) => plan.points.has(n.key)).map((n) => [n.key, n]));
  const roots = scene.boxes.filter((b) => !boxes.has(b.parent ?? ''));
  function path(id: string) {
    const result: string[] = [];
    let box = boxes.get(nodes.get(id)?.box ?? id);
    while (box) {
      result.unshift(box.id);
      box = boxes.get(box.parent ?? '');
    }
    return result;
  }
  // Pack roots into depth-balanced columns with the largest district in
  // the middle. A provider can own any number of independent accounts.
  const districts = roots
    .map((root) => {
      const r = plan.rects.get(root.id)!;
      return { id: root.id, r, w: r.x1 - r.x0, d: r.z1 - r.z0 };
    })
    .sort((a, b) => b.w * b.d - a.w * a.d || a.id.localeCompare(b.id));
  const count = Math.ceil(Math.sqrt(districts.length));
  const columns = Array.from({ length: count }, () => ({ depth: 0, width: 0, items: [] as typeof districts }));
  for (const district of districts) {
    const column = columns.reduce((a, b) => (a.depth <= b.depth ? a : b));
    column.items.push(district);
    column.depth += district.d + 5;
    column.width = Math.max(column.width, district.w);
  }
  if (columns.length > 2) columns.splice(Math.floor(count / 2), 0, columns.shift()!);
  const offsets = new Map<string, { x: number; z: number }>();
  let left = -(columns.reduce((s, c) => s + c.width + 5, 0) - 5) / 2;
  for (const c of columns) {
    let top = -(c.depth - 5) / 2;
    for (const { id, r, d } of c.items) {
      offsets.set(id, { x: left + c.width / 2 - (r.x0 + r.x1) / 2, z: top - r.z0 });
      top += d + 5;
    }
    left += c.width + 5;
  }
  const offset = (id: string) => offsets.get(path(id)[0])!;
  const floors = new Map<
    string,
    { x: number; z: number; w: number; d: number; y: number; level: number; rise: number }
  >();
  const rise: Record<string, number> = { cluster: 4.3, subnet: 2.3, vpc: 1.7, global: 1.55, project: 2.3 };
  for (const [id, r] of plan.rects) {
    const ids = path(id);
    const origin = offset(id);
    const steps = ids.map((k) => rise[boxes.get(k)!.kind] ?? 1.65);
    floors.set(id, {
      x: origin.x + (r.x0 + r.x1) / 2,
      z: origin.z + (r.z0 + r.z1) / 2,
      w: r.x1 - r.x0,
      d: r.z1 - r.z0,
      level: ids.length - 1,
      y: steps.reduce((a, b) => a + b, 0),
      rise: steps[steps.length - 1],
    });
  }
  const positions = new Map(
    [...nodes].map(([key]) => {
      const origin = offset(key);
      const p = plan.points.get(key)!;
      return [key, { x: origin.x + p.x, z: origin.z + p.z }];
    }),
  );
  // Network rules are permissions. They must never be rendered as traffic.
  const edges = scene.edges.filter((e) => e.kind !== 'network_allow' && nodes.has(e.from) && nodes.has(e.to));
  const { impact, flight } = graph(nodes, edges);
  return {
    boxes,
    nodes,
    roots,
    floors,
    positions,
    path,
    edges,
    impact,
    flight,
    journey: flight(),
  };
}

// Local heights above each floor. In the packed view a parent's ceiling must
// clear the children's roofs, even when all resources live in a nested box.
export function roomHeights(
  floors: ReadonlyMap<string, { level: number; rise: number }>,
  boxes: ReadonlyMap<string, { kind: string; parent?: string }>,
  resources: Iterable<{ box: string; top: number }>,
) {
  const heights = new Map<string, { packed: number; split: number }>();
  for (const [id, b] of boxes) {
    if (['vpc', 'subnet', 'public', 'private', 'cluster'].includes(b.kind)) {
      heights.set(id, { packed: 0, split: 3 });
    }
  }
  for (const { box, top } of resources) {
    const h = heights.get(box);
    if (h) h.split = Math.max(h.split, top + 1.1);
  }
  for (const [id, f] of [...floors].sort((a, b) => b[1].level - a[1].level)) {
    const h = heights.get(id);
    if (!h) continue;
    h.packed = Math.max(h.packed, h.split);
    const parent = heights.get(boxes.get(id)?.parent ?? '');
    if (parent) parent.packed = Math.max(parent.packed, f.rise + h.packed + 1.35);
  }
  return heights;
}
