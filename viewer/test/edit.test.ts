// Run with: npm test (node --test strips the types).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { handEdgeName, renamedKey } from '../src/edit.ts';

test('renamedKey follows a synced resource to the name it was given', () => {
  const key = 'queue["arn:aws:sqs:ap-northeast-2:111122223333:demo-orders"]';
  assert.equal(renamedKey(key, 'created queue demo-orders in annotations.iw'), 'queue.demo-orders');
  // A named resource keeps its key; an update names no new block.
  assert.equal(renamedKey('service.api', 'created service api-2 in annotations.iw'), 'service.api');
  assert.equal(renamedKey(key, 'updated queue demo-orders in annotations.iw'), key);
});

test('handEdgeName finds the block name of hand-written connections only', () => {
  assert.equal(handEdgeName({ id: 'connection.api_to_web', observed: false }), 'api_to_web');
  assert.equal(handEdgeName({ id: 'observed:sg-123', observed: true }), '');
  assert.equal(handEdgeName({ id: 'connection.x', observed: true }), '');
});
