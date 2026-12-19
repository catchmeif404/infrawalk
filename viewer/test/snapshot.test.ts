import { test } from 'node:test';
import assert from 'node:assert/strict';
import { exportMap, importMap, mcpSetup } from '../src/snapshot.ts';
import type { Document, Scene } from '../src/types.ts';

const scene: Scene = {
  name: 'current',
  title: '',
  boxes: [{ id: 'account', title: 'Demo', kind: 'account' }],
  nodes: [
    {
      key: 'service.api',
      kind: 'service',
      origin: 'named',
      box: 'account',
      title: 'API',
      details: [],
      notes: ['demo'],
    },
  ],
  edges: [{ id: 'connection.demo', from: 'account', to: 'service.api', kind: 'deploy', observed: false }],
};
const doc: Document = {
  title: 'Example',
  editable: true,
  version: 'private-version',
  mcp: { command: 'private-binary', directory: 'private-path' },
  current: scene,
  systems: null,
  targets: [],
  errors: [],
  warnings: 0,
  spaces: [{ ...scene, name: 'private-space' }],
};

test('snapshots keep a single graph and cannot restore server capabilities', async () => {
  const text = await exportMap(doc, scene).text();
  assert.doesNotMatch(text, /private-|editable/);
  const map = importMap(JSON.stringify({ ...JSON.parse(text), mcp: doc.mcp, editable: true }));
  assert.deepEqual(map.current, scene);
  assert.equal(map.editable, false);
  assert.equal(map.mcp, undefined);
});

test('invalid files, cycles, duplicate keys, missing references and unknown versions are rejected', async () => {
  const file = JSON.parse(await exportMap(doc, scene).text());
  assert.throws(() => importMap('not json'));
  assert.throws(() => importMap(JSON.stringify({ ...file, version: 2 })));
  for (const bad of [
    { boxes: [{ ...scene.boxes[0], parent: 'account' }] },
    { nodes: [...scene.nodes, ...scene.nodes] },
    { nodes: [] },
    { nodes: [{ ...scene.nodes[0], kind: 'constructor' }] },
    { edges: [{ ...scene.edges[0], to: 'unknown' }] },
  ])
    assert.throws(() => importMap(JSON.stringify({ ...file, scene: { ...scene, ...bad } })));
});

test('MCP setup quotes shell paths and uses distinct read-only and edit arguments', () => {
  const dir = "/tmp/demo's map";
  assert.equal(
    mcpSetup('/opt/infra walk', dir, 'codex', true),
    "codex mcp add infrawalk-demo-s-map -- '/opt/infra walk' mcp --read-only '/tmp/demo'\\''s map'",
  );
  const config = JSON.parse(mcpSetup('infrawalk', dir, 'json', false));
  assert.deepEqual(config.mcpServers['infrawalk-demo-s-map'].args, ['mcp', dir]);
  assert.match(mcpSetup('infrawalk', dir, 'claude', true), /^claude mcp add .* mcp --read-only /);
});
