import { test } from 'node:test';
import assert from 'node:assert/strict';
import { digest, strength } from '../world/live.ts';
import type { LiveLink, LiveSnapshot } from '../world/live.ts';

const link = (from: string, to: string, second: number, kind = 'gossip'): LiveLink => ({
  from,
  to,
  kind,
  first: '2026-12-30T08:00:00Z',
  last: `2026-12-30T08:00:${String(second).padStart(2, '0')}Z`,
  count: 1,
});
const peer = (key: string, quiet: boolean, inbound = 0) => ({
  key,
  last: '2026-12-30T08:00:00Z',
  inbound,
  outbound: 0,
  quiet,
});
const snapshot = (links: LiveLink[], peers: LiveSnapshot['peers'] = []): LiveSnapshot => ({
  now: '2026-12-30T08:00:40Z',
  ttlSeconds: 60,
  links,
  peers,
  unlisted: 0,
  invalid: 0,
  dropped: 0,
  ended: false,
});
const all = () => true;

test('two directions become one line with the most recent age', () => {
  const d = digest(snapshot([link('a', 'b', 10), link('b', 'a', 30), link('a', 'c', 20)]), all);
  assert.equal(d.contacts.length, 2);
  assert.deepEqual([d.contacts[0].oneWay, d.contacts[0].age], [false, 10]);
  assert.deepEqual(d.oneWay.map((c) => [c.from, c.to]), [['a', 'c']]);
});

test('another protocol does not count as the reverse direction', () => {
  assert.equal(digest(snapshot([link('a', 'b', 10), link('b', 'a', 10, 'http')]), all).oneWay.length, 2);
});

test('quiet peers, transient peers and resources the scene does not show', () => {
  const s = snapshot([link('a', 'hidden', 10), link('a', 'a', 10)], [peer('a', true), peer('b', false, 3), peer('hidden', true, 9)]);
  const d = digest(s, (key) => key !== 'hidden');
  assert.deepEqual([d.contacts.length, d.quiet.map((p) => p.key), d.transient], [0, ['a'], 3]);
});

test('a line fades to nothing at the TTL', () => {
  assert.deepEqual([0, 30, 60, 90, -5].map((age) => strength(age, 60)), [1, 0.5, 0, 0, 1]);
});
