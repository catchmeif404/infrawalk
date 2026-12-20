import { Vector3 } from 'three';
import { conduit } from '../world/cabling.ts';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeWorld, roomHeights } from '../world/model.ts';
import type { Scene } from '../src/types.ts';

function sample(): Scene {
  const scene: Scene = {
    name: 'demo',
    title: 'Store',
    boxes: [
      { id: 'edge', title: 'Edge', kind: 'account', provider: 'cloudflare' },
      { id: 'prod', title: 'Production', kind: 'account', provider: 'aws' },
      { id: 'net', title: 'VPC', kind: 'vpc', parent: 'prod' },
      { id: 'subnet', title: 'Subnet', kind: 'subnet', parent: 'net' },
      { id: 'cluster', title: 'Core', kind: 'cluster', parent: 'subnet' },
      { id: 'global', title: 'Other', kind: 'global', parent: 'prod' },
    ],
    nodes: [],
    edges: [],
  };
  const steps = [
    ['edge-api', 'edge', 'function'],
    ['lb', 'net', 'load_balancer'],
    ['service.api', 'cluster', 'service'],
    ['queue.orders', 'global', 'queue'],
    ['service.worker', 'cluster', 'service'],
  ];
  for (const [i, [key, box, kind]] of steps.entries()) {
    scene.nodes.push({ key, box, kind, title: key, origin: 'observed', details: [] });
    if (i) scene.edges.push({ id: String(i), kind: 'http', from: steps[i - 1][0], to: key, observed: true });
  }
  return scene;
}

test('World preserves the store hierarchy and puts resources on their own floor', () => {
  const source = sample(),
    copy = structuredClone(source);
  const world = makeWorld(source);
  assert.deepEqual(source, copy);
  assert.deepEqual(world.path('service.api'), ['prod', 'net', 'subnet', 'cluster']);
  for (const [id, child] of world.floors) {
    const parent = world.floors.get(world.boxes.get(id)!.parent ?? '');
    if (!parent) continue;
    assert.equal(parent.level + 1, child.level);
    assert.ok(child.y > parent.y);
    assert.ok(Math.abs(child.x - parent.x) + child.w / 2 <= parent.w / 2);
    assert.ok(Math.abs(child.z - parent.z) + child.d / 2 <= parent.d / 2);
  }
  for (const [id, p] of world.positions) {
    const floor = world.floors.get(world.nodes.get(id)!.box)!;
    assert.ok(Math.abs(p.x - floor.x) < floor.w / 2 && Math.abs(p.z - floor.z) < floor.d / 2);
  }
});
test('The ride follows only existing directed dependencies and stops on a gap', () => {
  const source = sample();
  assert.deepEqual(
    makeWorld(source).journey.map((e) => e.id),
    ['1', '2', '3', '4'],
  );
  source.edges[2].kind = 'network_allow';
  const world = makeWorld(source);
  assert.deepEqual(
    world.journey.map((e) => e.id),
    ['1', '2'],
  );
  assert.ok(!world.edges.some((e) => e.kind === 'network_allow'));
});

test('Nested network rooms clear the tallest icon and contain every child roof', () => {
  const { floors, boxes } = makeWorld(sample());
  const h = roomHeights(floors, boxes, [
    { box: 'cluster', top: 6.1 },
    { box: 'cluster', top: 2 },
    { box: 'subnet', top: 4.5 },
  ]);
  assert.ok(h.get('cluster')!.packed > 6.1);
  for (const [parent, child] of [
    ['net', 'subnet'],
    ['subnet', 'cluster'],
  ]) {
    assert.ok(h.get(parent)!.packed > floors.get(child)!.rise + h.get(child)!.packed);
    assert.ok(h.get(parent)!.split < h.get(parent)!.packed);
  }
  assert.ok(h.get('subnet')!.split > 4.5);
  assert.ok(!h.has('prod'));
  assert.ok(!h.has('global'));
});

test('Many accounts of the same provider and a loose resource have independent floors', () => {
  const s = sample();
  for (let i = 0; i < 21; i++) s.boxes.push({ id: 'prod' + i, title: 'prod', kind: 'account', provider: 'aws' });
  s.nodes.push({ ...s.nodes[0], key: 'unassigned', box: '' });
  const w = makeWorld(s);
  assert.ok(w.positions.has('unassigned'));
  for (const a of w.roots)
    for (const b of w.roots)
      if (a !== b) {
        const u = w.floors.get(a.id)!,
          v = w.floors.get(b.id)!;
        assert.ok(Math.abs(u.x - v.x) >= (u.w + v.w) / 2 || Math.abs(u.z - v.z) >= (u.d + v.d) / 2);
      }
  assert.equal(s.nodes.at(-1)?.box, '');
});

test('Impact follows dependencies through cycles, filtering deployment and permissions', () => {
  const s = sample();
  s.edges[2].kind = s.edges[3].kind = 'queue';
  s.edges.push({ id: 'cycle', kind: 'http', from: 'service.api', to: 'edge-api', observed: true });
  const w = makeWorld(s);
  assert.deepEqual(
    [...w.impact('queue.orders').distance],
    [
      ['service.api', 1],
      ['service.worker', 1],
      ['lb', 2],
      ['edge-api', 3],
    ],
  );
  assert.equal(w.impact('service.worker').distance.size, 0);
  s.edges[1].kind = 'deploy';
  s.edges[3].kind = 'network_allow';
  assert.deepEqual([...makeWorld(s).impact('queue.orders').distance], [['service.api', 1]]);
});

test('Shared listener matches only compatible hosts, for both impact and flight', () => {
  const s = sample();
  s.edges[0].hosts = ['store.example'];
  Object.assign(s.edges[1], { via: 'alb_rule', hosts: ['admin.example'] });
  const w = makeWorld(s);
  assert.ok(!w.impact('service.api').distance.has('edge-api'));
  assert.deepEqual(
    w.flight('edge-api').map((e) => e.id),
    ['1'],
  );
  s.edges[0].hosts = ['admin.example'];
  assert.equal(makeWorld(s).impact('service.api').distance.get('edge-api'), 2);
});

test('Resource names and keys do not control flights', () => {
  const s = sample();
  for (const n of s.nodes) n.key = 'dev/' + n.key;
  for (const e of s.edges) {
    e.from = 'dev/' + e.from;
    e.to = 'dev/' + e.to;
  }
  const w = makeWorld(s);
  assert.equal(w.journey.length, 4);
  assert.equal(w.flight('dev/service.api')[0].to, 'dev/queue.orders');
  assert.equal(w.flight('dev/service.worker').length, 4);
});

test('Local wiring stays low and cross-account bridges pass through both boundaries', () => {
  const a = new Vector3(0, 5, 0),
    b = new Vector3(20, 5, 0);
  const f = { x: 0, z: 0, w: 10, d: 10 },
    g = { ...f, x: 20 };
  const local = conduit(a, new Vector3(3, 5, 0), f, f, 1, false, 0);
  assert.ok(local.slice(1, -1).every((p) => p.y < 1.5));
  const bridge = conduit(a, b, f, g, 5, true, 0);
  assert.equal(bridge[1].x, 5);
  assert.equal(bridge[3].x, 15);
  assert.ok(bridge[2].y > bridge[1].y);
});
