// Run with: npm test (node --test strips the types).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { analyze, isDynamoDB, percent, uniqueConnections } from '../src/quality.ts';
import type { Box, Edge, Info, Node, Scene } from '../src/types.ts';

const info = (key: string, kind: string, origin: Info['origin'] = 'observed'): Info => ({ key, kind, title: key, origin, details: [] });
const node = (key: string, kind: string, box: string, extra: Partial<Node> = {}): Node => ({ ...info(key, kind, extra.origin), box, ...extra });
const edge = (from: string, to: string, kind = 'http', extra: Partial<Edge> = {}): Edge =>
  ({ id: `${from}>${to}>${kind}>${extra.observed}`, from, to, kind, observed: true, ...extra });
const scene = (s: Partial<Scene>): Scene => ({ name: 'current', title: 'demo', boxes: [], nodes: [], edges: [], ...s });

test('percent: one decimal, em dash only for no total', () => {
  assert.equal(percent({ part: 1, total: 3 }), '33.3%');
  assert.equal(percent({ part: 3, total: 3 }), '100.0%');
  assert.equal(percent({ part: 0, total: 3 }), '0.0%');
  assert.equal(percent({ part: 0, total: 0 }), '—');
});

test('empty map reports zeros without throwing', () => {
  const r = analyze(scene({}));
  assert.deepEqual(r.resources, { part: 0, total: 0 });
  assert.deepEqual(r.connections, { part: 0, total: 0 });
  assert.equal(r.permissions, 0);
  assert.deepEqual([r.evidence, r.unconnected, r.placement, r.manual, r.gaps], [[], [], [], [], []]);
});

test('resources include hidden nodes and box.info, dedup by kind/key, skip bare boxes and removed', () => {
  const boxes: Box[] = [
    { id: 'acct', kind: 'account', title: 'acct', info: info('acct', 'account', 'written') },
    { id: 'tier', kind: 'private', title: 'synthetic tier' },
    { id: 'vpc', kind: 'vpc', title: 'v', parent: 'acct', info: info('vpc', 'vpc', 'named') },
  ];
  const nodes: Node[] = [
    node('svc', 'service', 'vpc'),
    node('svc', 'service', 'vpc'), // duplicate
    node('vpc', 'vpc', 'acct', { origin: 'written' }), // same kind/key as box.info: observed wins
    node('hid', 'database', 'vpc', { hidden: true, origin: 'written' }),
    node('gone', 'cache', 'vpc', { change: 'removed' }),
  ];
  const r = analyze(scene({ boxes, nodes }));
  // acct(written) vpc(named) svc(observed) hid(written): 2 of 4
  assert.deepEqual(r.resources, { part: 2, total: 4 });
});

test('connections: dedup by from/to/kind, observed preferred, permissions apart', () => {
  const edges: Edge[] = [
    edge('a', 'b', 'sql', { observed: false, via: 'manual' }),
    edge('a', 'b', 'sql', { observed: true, via: 'env' }),
    edge('a', 'b', 'http', { observed: false, via: 'manual' }),
    edge('b', 'a', 'sql', { observed: true, via: 'env' }), // other direction is its own connection
    edge('a', 'c', 'network_allow'),
    edge('a', 'c', 'network_allow'),
    edge('c', 'a', 'network_allow'),
    edge('a', 'd', 'http', { change: 'removed' }),
  ];
  assert.equal(uniqueConnections(edges).length, 3);
  const r = analyze(scene({ edges }));
  assert.deepEqual(r.connections, { part: 2, total: 3 });
  assert.equal(r.permissions, 2);
  assert.deepEqual(r.evidence, [{ via: 'env', count: 2 }, { via: 'manual', count: 1 }]);
  assert.deepEqual(r.manual.map(m => [m.from.key, m.to.key, m.kind]), [['a', 'b', 'http']]);
});

test('unconnected ignores permission-only edges, hidden, structural and bare boxes', () => {
  const nodes: Node[] = [
    node('web', 'service', 'x'), node('db', 'database', 'x'), node('lonely', 'bucket', 'x'),
    node('perm', 'cache', 'x'), node('hid', 'queue', 'x', { hidden: true }), node('v', 'vpc', 'x'),
  ];
  const edges = [edge('web', 'db', 'sql'), edge('web', 'perm', 'network_allow')];
  const r = analyze(scene({ nodes, edges, boxes: [{ id: 'x', kind: 'global', title: 'x' }] }));
  assert.deepEqual(r.unconnected.map(u => u.key), ['lonely', 'perm']);
});

test('placement review: only AWS VPC-scoped kinds outside network boxes without subnets', () => {
  const boxes: Box[] = [
    { id: 'aws', kind: 'account', title: 'aws', provider: 'aws', info: info('aws', 'account') },
    { id: 'vpc', kind: 'vpc', title: 'vpc', parent: 'aws' },
    { id: 'tier', kind: 'private', title: 'tier', parent: 'vpc' },
    { id: 'glob', kind: 'global', title: 'g', parent: 'aws' },
    { id: 'sb', kind: 'account', title: 'sb', provider: 'supabase' },
    { id: 'sbglob', kind: 'global', title: 'g', parent: 'sb' },
  ];
  const nodes: Node[] = [
    node('ok', 'service', 'tier'),
    node('lost', 'database', 'glob'),
    node('hasSubnets', 'cache', 'glob', { subnets: ['subnet-1'] }),
    node('bucket', 'bucket', 'glob'), // account-wide by nature
    node('fn', 'function', 'glob'), // may or may not be in a VPC: not flagged
    node('pg', 'database', 'sbglob'), // not an AWS account
    node('orphan', 'service', 'missing'), // unknown box: not confirmed AWS, not flagged
  ];
  assert.deepEqual(analyze(scene({ boxes, nodes })).placement.map(p => p.key), ['lost']);
});

test('gaps are passed through', () => {
  const gaps = [{ source: 'demo', type: 'aws', account: 'acct', skipped: ['ecs'] }];
  assert.deepEqual(analyze(scene({}), gaps).gaps, gaps);
});

test('placement review skips DynamoDB by engine detail (any case), platform or ARN', () => {
  const boxes: Box[] = [
    { id: 'aws', kind: 'account', title: 'aws', provider: 'aws', info: info('aws', 'account') },
    { id: 'glob', kind: 'global', title: 'g', parent: 'aws' },
  ];
  const arn = 'arn:aws:dynamodb:ap-northeast-2:111122223333:table/demo-carts';
  const nodes: Node[] = [
    node(arn, 'database', 'glob', { title: 'demo-carts', details: [{ label: 'engine', value: 'dynamodb' }] }),
    node('byEngine', 'database', 'glob', { details: [{ label: 'engine', value: 'DynamoDB' }] }),
    node('byPlatform', 'database', 'glob', { details: [{ label: 'platform', value: 'DYNAMODB' }] }),
    node('ARN:AWS:DYNAMODB:r:1:table/x', 'database', 'glob'),
    node('pg', 'database', 'glob', { details: [{ label: 'engine', value: 'postgres' }] }),
  ];
  assert.deepEqual(analyze(scene({ boxes, nodes })).placement.map(p => p.key), ['pg']);
  assert.equal(isDynamoDB(nodes[4]), false);
});

test('auto resources count only observed or named origins', () => {
  const nodes: Node[] = [
    node('a', 'service', 'x', { origin: 'observed' }),
    node('b', 'service', 'x', { origin: 'named' }),
    node('c', 'service', 'x', { origin: 'written' }),
    node('d', 'service', 'x', { origin: '' as Info['origin'] }),
  ];
  assert.deepEqual(analyze(scene({ nodes })).resources, { part: 2, total: 4 });
});
