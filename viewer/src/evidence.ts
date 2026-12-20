// Connection evidence grading. Pure functions shared by the Map panel, the
// Quality dialog and World. A level says what kind of source a link came from;
// it is not a probability and never claims a link is live or verified.
import type { Lang } from './i18n.ts';
import type { Edge } from './types.ts';

export const EvidenceLevel = {
  Explicit: 'explicit',
  Derived: 'derived',
  Written: 'written',
  Permission: 'permission',
  Unknown: 'unknown',
} as const;
export type EvidenceLevel = (typeof EvidenceLevel)[keyof typeof EvidenceLevel];

/** Display order: strongest source first. */
export const EVIDENCE_LEVELS: readonly EvidenceLevel[] = [
  EvidenceLevel.Explicit, EvidenceLevel.Derived, EvidenceLevel.Written, EvidenceLevel.Permission, EvidenceLevel.Unknown,
];

export const EvidenceReason = {
  Permission: 'permission',
  Written: 'written',
  SecretMetadata: 'secret_metadata',
  ManagedSecret: 'managed_secret',
  SecretAssociation: 'secret_association',
  EnvFile: 'env_file',
  Config: 'config',
  HostMatch: 'host_match',
  IpMatch: 'ip_match',
  EnvHint: 'env_hint',
  Unknown: 'unknown',
} as const;
export type EvidenceReason = (typeof EvidenceReason)[keyof typeof EvidenceReason];

export interface EvidenceGrade { level: EvidenceLevel; reason: EvidenceReason }

const PERMISSION_KIND = 'network_allow';
const MANUAL = 'manual';
const SECRET_KIND = 'secret';
const SQL_KIND = 'sql';
const MANAGED_SECRET_TEXT = 'managed secret';
const ENV_FILE_TEXT = 'environment file';

const Via = { SecurityGroup: 'security_group', NatIp: 'nat_ip', Dns: 'dns', Env: 'env', SecretRef: 'secret_ref' } as const;

/** Sources that read an exact setting of the resource itself. */
const CONFIG_VIAS: ReadonlySet<string> = new Set(['alb_rule', 'binding', 'route', 'origin', 'integration', 'image', 'workflow', 'trigger']);

/** normalizeVia trims and lower-cases, so ' Manual ' counts as manual. */
export function normalizeVia(via: string | undefined): string {
  return (via ?? '').trim().toLowerCase();
}

export function gradeEdge(e: Pick<Edge, 'kind' | 'via' | 'evidence' | 'observed'>): EvidenceGrade {
  const via = normalizeVia(e.via);
  const text = (e.evidence ?? '').toLowerCase();
  const g = (level: EvidenceLevel, reason: EvidenceReason): EvidenceGrade => ({ level, reason });
  if (e.kind === PERMISSION_KIND) return g(EvidenceLevel.Permission, EvidenceReason.Permission);
  if (via === MANUAL || !e.observed) return g(EvidenceLevel.Written, EvidenceReason.Written);
  switch (via) {
    case Via.SecurityGroup: return g(EvidenceLevel.Permission, EvidenceReason.Permission);
    case Via.SecretRef:
      if (e.kind === SECRET_KIND) return g(EvidenceLevel.Explicit, EvidenceReason.SecretMetadata);
      if (e.kind === SQL_KIND && text.includes(MANAGED_SECRET_TEXT)) return g(EvidenceLevel.Explicit, EvidenceReason.ManagedSecret);
      return g(EvidenceLevel.Derived, EvidenceReason.SecretAssociation);
    case Via.Env: return text.includes(ENV_FILE_TEXT) ? g(EvidenceLevel.Explicit, EvidenceReason.EnvFile) : g(EvidenceLevel.Derived, EvidenceReason.EnvHint);
    case Via.Dns: return g(EvidenceLevel.Derived, EvidenceReason.HostMatch);
    case Via.NatIp: return g(EvidenceLevel.Derived, EvidenceReason.IpMatch);
  }
  return CONFIG_VIAS.has(via) ? g(EvidenceLevel.Explicit, EvidenceReason.Config) : g(EvidenceLevel.Unknown, EvidenceReason.Unknown);
}

export interface EvidenceGroup<E> { level: EvidenceLevel; edges: E[] }

/** groupByLevel splits edges by level in display order; empty levels are left out. */
export function groupByLevel<E extends Pick<Edge, 'kind' | 'via' | 'evidence' | 'observed'>>(edges: readonly E[]): EvidenceGroup<E>[] {
  const by = new Map<EvidenceLevel, E[]>();
  for (const e of edges) {
    const level = gradeEdge(e).level;
    const list = by.get(level);
    if (list) list.push(e);
    else by.set(level, [e]);
  }
  return EVIDENCE_LEVELS.filter(l => by.has(l)).map(level => ({ level, edges: by.get(level)! }));
}

/** countByLevel counts edges per level, with every level present. */
export function countByLevel(edges: readonly Pick<Edge, 'kind' | 'via' | 'evidence' | 'observed'>[]): Record<EvidenceLevel, number> {
  const out = Object.fromEntries(EVIDENCE_LEVELS.map(l => [l, 0])) as Record<EvidenceLevel, number>;
  for (const e of edges) out[gradeEdge(e).level]++;
  return out;
}

type Text = Record<Lang, string>;

export const LEVEL_LABEL: Record<EvidenceLevel, Text> = {
  [EvidenceLevel.Explicit]: { en: 'Explicit config', ko: '설정 명시' },
  [EvidenceLevel.Derived]: { en: 'Derived', ko: '설정 추론' },
  [EvidenceLevel.Written]: { en: 'Hand-written', ko: '직접 작성' },
  [EvidenceLevel.Permission]: { en: 'Permission only', ko: '접근 허용' },
  [EvidenceLevel.Unknown]: { en: 'Unknown', ko: '근거 미상' },
};

export const REASON_TEXT: Record<EvidenceReason, Text> = {
  [EvidenceReason.Permission]: { en: 'Network access is allowed. This does not show the path is used.', ko: '네트워크 접근이 허용돼 있어요. 실제로 쓰인다는 뜻은 아니에요.' },
  [EvidenceReason.Written]: { en: 'Written by hand; sync has not observed it.', ko: '직접 적은 연결이에요. sync로는 관찰되지 않았어요.' },
  [EvidenceReason.SecretMetadata]: { en: 'Secret reference found in the resource settings (name only).', ko: '리소스 설정에서 찾은 시크릿 참조예요(이름만).' },
  [EvidenceReason.ManagedSecret]: { en: 'RDS managed secret attached to this database.', ko: '이 데이터베이스에 연결된 RDS 관리형 시크릿이에요.' },
  [EvidenceReason.SecretAssociation]: { en: 'Derived from a secret reference that points at this database.', ko: '이 데이터베이스를 가리키는 시크릿 참조에서 유추했어요.' },
  [EvidenceReason.EnvFile]: { en: 'Environment file named in the resource settings.', ko: '리소스 설정에 적힌 환경 파일이에요.' },
  [EvidenceReason.Config]: { en: 'Read from an exact setting of the resource.', ko: '리소스의 설정값에서 읽었어요.' },
  [EvidenceReason.HostMatch]: { en: 'Matched by DNS or host name.', ko: 'DNS나 호스트 이름이 일치해서 유추했어요.' },
  [EvidenceReason.IpMatch]: { en: 'Matched by NAT IP address.', ko: 'NAT IP 주소가 일치해서 유추했어요.' },
  [EvidenceReason.EnvHint]: { en: 'Matched from an environment variable value; a hint, not a declared link.', ko: '환경 변수 값에서 유추했어요. 선언된 연결이 아닌 단서예요.' },
  [EvidenceReason.Unknown]: { en: 'The source of this link is not recognised.', ko: '이 연결의 출처를 알 수 없어요.' },
};
