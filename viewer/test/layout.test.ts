// Run with: npm test (node --test strips the types).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fitSpan, layout, withoutDNS, type Rect } from '../src/layout.ts';
import type { Box, Node, Scene } from '../src/types.ts';

function box(id: string, kind: Box['kind'], parent?: string): Box {
  return { id, kind, title: id, parent };
}

function node(key: string, boxId: string): Node {
  return { key, kind: 'service', title: key, origin: 'observed', details: [], box: boxId };
}

// A map shaped like the demo: one big AWS account with a VPC and an
// account-wide box, smaller accounts from plugins, and the outside box.
function demoScene(extraAccounts = 0): Scene {
  const boxes: Box[] = [
    box('outside', 'outside'),
    box('aws', 'account'), box('vpc', 'vpc', 'aws'), box('pub', 'public', 'vpc'), box('priv', 'private', 'vpc'),
    box('core', 'cluster', 'priv'), box('aws-global', 'global', 'aws'),
    box('railway', 'account'), box('supabase', 'account'), box('reviews', 'project', 'supabase'),
    box('cloudflare', 'account'), box('cf-global', 'global', 'cloudflare'),
  ];
  for (let i = 0; i < extraAccounts; i++) boxes.push(box(`extra-${i}`, 'account'));
  const nodes: Node[] = [];
  const fill = (boxId: string, n: number) => { for (let i = 0; i < n; i++) nodes.push(node(`${boxId}-${i}`, boxId)); };
  fill('outside', 1); fill('pub', 2); fill('priv', 3); fill('core', 4); fill('aws-global', 10);
  fill('railway', 2); fill('reviews', 5); fill('cf-global', 8);
  for (let i = 0; i < extraAccounts; i++) fill(`extra-${i}`, 1 + (i % 4) * 3);
  return { name: 'current', title: 'demo', boxes, nodes, edges: [] };
}

function topLevel(s: Scene, rects: Map<string, Rect>): Rect[] {
  return s.boxes.filter(b => !b.parent).map(b => rects.get(b.id)!);
}

const groundOverlap = (a: Rect, b: Rect, gap: number) =>
  a.x0 < b.x1 + gap && b.x0 < a.x1 + gap && a.z0 < b.z1 + gap && b.z0 < a.z1 + gap;

test('top-level boxes keep a wide gap between them', () => {
  for (const extra of [0, 9]) {
    const s = demoScene(extra);
    const tops = topLevel(s, layout(s).rects);
    assert.equal(tops.length, 5 + extra);
    for (let i = 0; i < tops.length; i++) for (let j = i + 1; j < tops.length; j++) {
      assert.ok(!groundOverlap(tops[i], tops[j], 2.9), `boxes ${i} and ${j} are closer than the top-level gap`);
    }
  }
});

test('nested boxes still sit inside their parent', () => {
  const s = demoScene();
  const { rects } = layout(s);
  for (const b of s.boxes) {
    if (!b.parent) continue;
    const r = rects.get(b.id)!, p = rects.get(b.parent)!;
    assert.ok(r.x0 >= p.x0 && r.x1 <= p.x1 && r.z0 >= p.z0 && r.z1 <= p.z1, `${b.id} sticks out of ${b.parent}`);
  }
});

test('fitSpan leaves room for labels at the screen edges', () => {
  // A scene 10 units tall on screen in a 1000 × 500 stage: 36 px of 500 at top
  // and bottom leaves 428 px, so the half-height grows by 500/428.
  const span = fitSpan(1, 5, 1000, 500);
  assert.ok(Math.abs(span - 5 * 500 / 428) < 1e-9);
  // A wide scene is limited by the width instead.
  const wide = fitSpan(20, 1, 1000, 500);
  assert.ok(Math.abs(wide - 20 / (2 * (1 - 72 / 1000))) < 1e-9);
  // A tiny stage never divides by zero or goes negative.
  assert.ok(fitSpan(1, 1, 50, 20) > 0);
});

test('DNS layer removes records, their edges and vacant synthetic boxes only from the projection', () => {
  const sc: Scene = {
    name: 'current', title: 'demo',
    boxes: [box('vpc', 'vpc'), box('global', 'global'), box('a', 'subnet', 'vpc')],
    nodes: [{...node('dns', 'global'), kind: 'dns_record'}, node('api', 'vpc')],
    edges: [{id: 'route', kind: 'http', from: 'dns', to: 'api', observed: true}],
  };
  const map = withoutDNS(sc);
  assert.deepEqual(map.boxes.map(b => b.id), ['vpc', 'a']);
  assert.equal(map.edges.length, 0);
  assert.equal(layout(map).points.size, 1);
  assert.equal(layout(sc).points.size, 2);
  assert.equal(sc.edges.length, 1);
});
