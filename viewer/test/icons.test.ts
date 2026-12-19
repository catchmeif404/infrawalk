import { test } from 'node:test';
import assert from 'node:assert/strict';
import { makeIcon } from '../src/icons.ts';
import { iconKind, iconKinds } from '../src/sculpt.ts';
import { DARK, LIGHT } from '../src/theme.ts';

test('resource metadata identifies special models without changing the HCL kind', () => {
  for (const [kind, label, value, model] of [
    ['external', 'provider', 'github-actions', 'workflow'],
    ['external', 'provider', 'registry', 'registry'],
    ['database', 'platform', 'dynamodb', 'kv'],
    ['resource', 'type', 'cloudfront:distribution', 'cdn'],
    ['resource', 'type', 'apigateway:apis', 'api_gateway'],
    ['resource', 'type', 'secretsmanager:secret', 'secret'],
    ['resource', 'type', 'unknown', 'resource'],
  ]) assert.equal(iconKind({kind, details: [{label, value}]}), model);
});

test('all icon variants fit the picking footprint and share only geometry', () => {
  for (const theme of [LIGHT, DARK]) for (const kind of iconKinds) {
    const a = makeIcon(kind, theme, false, false);
    const b = makeIcon(kind, theme, false, false);
    assert.equal(a.group.children.length, 1);
    const mesh = a.group.children[0];
    assert.equal(mesh.geometry, b.group.children[0].geometry);
    assert.notEqual(a.materials[0], b.materials[0]);
    const detailed = mesh.geometry;
    a.setCompact(true);
    assert.ok(mesh.geometry.index.count < detailed.index.count, kind);
    for (const geometry of [mesh.geometry, detailed]) {
      const {min,max} = geometry.boundingBox;
      assert.ok(min.y >= -0.001 && max.y < 2, kind);
      assert.ok(min.x >= -.95 && min.z >= -.95 && max.x <= .95 && max.z <= .95, kind);
      assert.ok(geometry.attributes.normal.array.every(Number.isFinite), kind);
    }
    a.setCompact(false);
    assert.equal(mesh.geometry, detailed);
  }
});
