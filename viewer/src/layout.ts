// Box-in-box layout: each box is measured bottom-up (child boxes and a grid of
// its own nodes packed onto shelves), then placed top-down. Every level sits a
// slab higher than its parent so nested boxes read as stacked floors.

import type { Box, Scene } from './types';

export interface Rect { x0: number; z0: number; x1: number; z1: number; y: number; floor: number }
export interface Point { x: number; y: number; z: number }

export interface Layout {
  rects: Map<string, Rect>;
  points: Map<string, Point>;
  depth: Map<string, number>;
}

const CELL_X = 4.0;
const CELL_Z = 3.8;
const PAD = 1.0;
const HEAD = 2.0;
const GAP = 1.4;
const SLAB = 0.35;
const ROOT = '';
// Top-level boxes (accounts, outside) stand further apart than nested ones, so
// one account's walls and icons do not seem to spill into the next.
const ROOT_GAP = 3;

interface Block {
  kind: 'box' | 'nodes';
  id: string;
  keys: string[];
  cols: number;
  w: number;
  d: number;
  x: number;
  z: number;
  children: Block[];
}

export function layout(scene: Scene): Layout {
  const boxIds = new Set(scene.boxes.map(b => b.id));
  const kids = new Map<string, Box[]>();
  for (const b of scene.boxes) {
    const parent = b.parent && boxIds.has(b.parent) ? b.parent : ROOT;
    if (!kids.has(parent)) kids.set(parent, []);
    kids.get(parent)!.push(b);
  }
  const nodesIn = new Map<string, string[]>();
  for (const n of scene.nodes) {
    if (n.hidden) continue;
    const box = boxIds.has(n.box) ? n.box : ROOT;
    if (!nodesIn.has(box)) nodesIn.set(box, []);
    nodesIn.get(box)!.push(n.key);
  }
  const order: Record<string, number> = { outside: 0, account: 1, vpc: 2, subnet: 3, public: 3, private: 4, cluster: 5, global: 6 };

  const measure = (id: string, isRoot: boolean): Block => {
    const children = (kids.get(id) ?? [])
      .slice()
      .sort((a, b) => (order[a.kind] ?? 9) - (order[b.kind] ?? 9) || a.title.localeCompare(b.title))
      .map(b => measure(b.id, false));
    const keys = nodesIn.get(id) ?? [];
    if (keys.length) {
      // Up to 25 resources keep a narrow grid; more spread into a square so a
      // box with hundreds of resources is not one long row.
      const cols = keys.length > 25
        ? Math.ceil(Math.sqrt(keys.length * CELL_Z / CELL_X))
        : Math.max(1, Math.min(isRoot ? 6 : 5, Math.ceil(Math.sqrt(keys.length * 1.4))));
      children.push({ kind: 'nodes', id: `${id}#nodes`, keys, cols, w: cols * CELL_X, d: Math.ceil(keys.length / cols) * CELL_Z, x: 0, z: 0, children: [] });
    }
    const area = children.reduce((s, c) => s + c.w * c.d, 0);
    const maxW = Math.max(1, ...children.map(c => c.w), Math.sqrt(area) * (isRoot ? 2.0 : 1.5));
    let x = 0, z = 0, rowD = 0, w = 0;
    for (const c of children) {
      const gap = isRoot ? ROOT_GAP : GAP;
      if (x > 0 && x + c.w > maxW) { x = 0; z += rowD + gap; rowD = 0; }
      c.x = x; c.z = z; x += c.w + gap; rowD = Math.max(rowD, c.d); w = Math.max(w, c.x + c.w);
    }
    const inset = isRoot ? 0 : PAD;
    const head = isRoot ? 0 : HEAD;
    return { kind: 'box', id, keys: [], cols: 0, w: Math.max(w, CELL_X) + inset * 2, d: z + rowD + inset * 2 + head, x: 0, z: 0, children };
  };

  const out: Layout = { rects: new Map(), points: new Map(), depth: new Map() };
  const place = (b: Block, x0: number, z0: number, y: number, depth: number, isRoot: boolean) => {
    let ix = x0, iz = z0, floor = y;
    if (!isRoot) {
      floor = y + SLAB;
      out.rects.set(b.id, { x0, z0, x1: x0 + b.w, z1: z0 + b.d, y, floor });
      out.depth.set(b.id, depth);
      ix = x0 + PAD; iz = z0 + PAD + HEAD;
    }
    for (const c of b.children) {
      if (c.kind === 'box') { place(c, ix + c.x, iz + c.z, floor, depth + 1, false); continue; }
      c.keys.forEach((key, i) => {
        out.points.set(key, {
          x: ix + c.x + ((i % c.cols) + 0.5) * CELL_X,
          y: floor,
          z: iz + c.z + (Math.floor(i / c.cols) + 0.5) * CELL_Z,
        });
      });
    }
  };
  const root = measure(ROOT, true);
  place(root, -root.w / 2, -root.d / 2, 0, 0, true);
  return out;
}

// Room kept free at the edges when the map is fitted to the screen, in pixels.
export const FIT_PAD_X = 36;
export const FIT_PAD_Y = 36;

// fitSpan is the camera's half-height (world units) that shows a scene whose
// half-extents on screen are mx by my, with FIT_PAD pixels left at each edge
// of a width × height stage.
export function fitSpan(mx: number, my: number, width: number, height: number): number {
  const w = Math.max(1, width), h = Math.max(1, height);
  const fx = Math.max(0.5, 1 - (2 * FIT_PAD_X) / w);
  const fy = Math.max(0.5, 1 - (2 * FIT_PAD_Y) / h);
  return Math.max(my / fy, mx / ((w / h) * fx));
}


// Project only the visible graph. Preserve the source for search, comparison,
// domain links and editing. Empty real containers are still useful drop targets.
export function withoutDNS(source: Scene): Scene {
  const dns = new Set(source.nodes.filter(n => n.kind === 'dns_record').map(n => n.key));
  if (!dns.size) return source;
  const nodes = source.nodes.filter(n => !dns.has(n.key));
  const edges = source.edges.filter(e => !dns.has(e.from) && !dns.has(e.to));
  const occupied = new Set(nodes.map(n => n.box));
  const boxes = source.boxes.filter(b => b.kind !== 'global' || occupied.has(b.id));
  return { ...source, boxes, nodes, edges };
}
