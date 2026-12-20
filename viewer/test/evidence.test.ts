// Run with: npm test (node --test strips the types).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { countByLevel, EvidenceLevel, EvidenceReason, EVIDENCE_LEVELS, gradeEdge, groupByLevel, LEVEL_LABEL, REASON_TEXT } from '../src/evidence.ts';
import { analyze } from '../src/quality.ts';
import type { Edge } from '../src/types.ts';

const e = (kind: string, via: string | undefined, extra: Partial<Edge> = {}): Edge =>
  ({ id: `${kind}${via}${extra.evidence}`, from: 'a', to: 'b', kind, via, observed: true, ...extra });

test('grading by kind, via and evidence', () => {
  const cases: Array<[Edge, EvidenceLevel, EvidenceReason]> = [
    [e('network_allow', undefined), EvidenceLevel.Permission, EvidenceReason.Permission],
    [e('sql', 'security_group'), EvidenceLevel.Permission, EvidenceReason.Permission],
    [e('sql', 'manual', { observed: false }), EvidenceLevel.Written, EvidenceReason.Written],
    [e('http', ' Manual '), EvidenceLevel.Written, EvidenceReason.Written], // manual by via, even if marked observed
    [e('http', 'env', { observed: false }), EvidenceLevel.Written, EvidenceReason.Written],
    [e('http', 'binding'), EvidenceLevel.Explicit, EvidenceReason.Config],
    [e('http', 'alb_rule'), EvidenceLevel.Explicit, EvidenceReason.Config],
    [e('secret', 'secret_ref', { evidence: 'ECS secret reference DB' }), EvidenceLevel.Explicit, EvidenceReason.SecretMetadata],
    [e('sql', 'secret_ref', { evidence: 'RDS managed secret reference' }), EvidenceLevel.Explicit, EvidenceReason.ManagedSecret],
    [e('sql', 'secret_ref'), EvidenceLevel.Derived, EvidenceReason.SecretAssociation],
    [e('s3', 'env', { evidence: 'ECS environment file' }), EvidenceLevel.Explicit, EvidenceReason.EnvFile],
    [e('http', 'env', { evidence: 'variable X (task definition)' }), EvidenceLevel.Derived, EvidenceReason.EnvHint],
    [e('http', 'dns', { evidence: 'host name match' }), EvidenceLevel.Derived, EvidenceReason.HostMatch],
    [e('http', 'nat_ip'), EvidenceLevel.Derived, EvidenceReason.IpMatch],
    [e('http', undefined), EvidenceLevel.Unknown, EvidenceReason.Unknown],
    [e('http', 'something_new'), EvidenceLevel.Unknown, EvidenceReason.Unknown],
  ];
  for (const [edge, level, reason] of cases) assert.deepEqual(gradeEdge(edge), { level, reason }, `${edge.kind}/${edge.via}`);
});

test('grouping keeps display order and drops empty levels; counts include all levels', () => {
  const list = [e('http', 'dns'), e('http', 'binding'), e('http', 'binding', { to: 'c' }), e('http', undefined)];
  const groups = groupByLevel(list);
  assert.deepEqual(groups.map(g => [g.level, g.edges.length]), [[EvidenceLevel.Explicit, 2], [EvidenceLevel.Derived, 1], [EvidenceLevel.Unknown, 1]]);
  const c = countByLevel(list);
  assert.deepEqual(Object.keys(c), [...EVIDENCE_LEVELS]);
  assert.equal(c[EvidenceLevel.Permission], 0);
  assert.deepEqual(groupByLevel([]), []);
});

test('labels exist in both languages and avoid live/verified claims', () => {
  for (const l of EVIDENCE_LEVELS) for (const lang of ['en', 'ko'] as const) assert.ok(LEVEL_LABEL[l][lang]);
  for (const r of Object.values(EvidenceReason)) for (const lang of ['en', 'ko'] as const) {
    assert.ok(REASON_TEXT[r][lang]);
    assert.doesNotMatch(REASON_TEXT[r][lang], /\b(live|verified)\b|검증됨|실시간/i);
  }
  for (const l of EVIDENCE_LEVELS) assert.doesNotMatch(LEVEL_LABEL[l].en, /live|verified/i);
});

test('quality counts levels over unique connections and distinct permissions', () => {
  const edges = [
    e('http', 'binding', { id: '1' }),
    e('http', 'binding', { id: '2' }), // duplicate of 1
    e('sql', 'manual', { id: '3', observed: false, to: 'd' }),
    e('network_allow', 'security_group', { id: '4' }),
    e('network_allow', 'security_group', { id: '5' }),
    e('http', 'dns', { id: '6', to: 'z', change: 'removed' }),
  ];
  const r = analyze({ name: 'x', title: 'x', boxes: [], nodes: [], edges });
  assert.deepEqual(r.levels, { explicit: 1, derived: 0, written: 1, permission: 1, unknown: 0 });
});
