// Map quality: automation ratios of the current map. Pure functions; the
// dialog in qualityDialog.ts only draws the result. No accuracy is claimed:
// that needs an independently verified map (infrawalk benchmark).
import { countByLevel, EvidenceLevel } from './evidence.ts';
import type { Box, Edge, Gap, Info, Scene } from './types';

export const PERMISSION_KIND = 'network_allow';
export const REMOVED = 'removed';
export const WRITTEN = 'written';
export const OBSERVED = 'observed';
export const NAMED = 'named';
/** Serverless key-value store: never inside a VPC. */
const DYNAMODB = 'dynamodb';
const ENGINE_LABELS: ReadonlySet<string> = new Set(['engine', 'platform']);
/** The root box of a provider whose resources can sit in a VPC. */
const VPC_PROVIDER = 'aws';
/** Resource kinds that always run inside a VPC (conservative list). */
const VPC_KINDS: ReadonlySet<string> = new Set(['service', 'database', 'cache', 'instance', 'load_balancer', 'nat']);
/** Structural kinds: containers, never expected to have connections. */
const STRUCTURAL_KINDS: ReadonlySet<string> = new Set(['account', 'vpc', 'subnet']);
/** Box kinds that confirm a network placement. */
const NETWORK_BOXES: ReadonlySet<string> = new Set(['vpc', 'subnet', 'public', 'private']);

export interface Ratio { part: number; total: number }
export interface ViaCount { via: string; count: number }
export interface ResourceRef { key: string; title: string; kind: string }
export interface LinkRef { from: ResourceRef; to: ResourceRef; kind: string; via: string }

export interface QualityReport {
  resources: Ratio;
  connections: Ratio;
  /** Distinct directed network_allow links, counted apart. */
  permissions: number;
  /** Unique connections by evidence, most common first. */
  evidence: ViaCount[];
  /** Connections by evidence level; permission is the distinct allowed paths. */
  levels: Record<EvidenceLevel, number>;
  unconnected: ResourceRef[];
  placement: ResourceRef[];
  manual: LinkRef[];
  gaps: Gap[];
}

const live = (change?: string) => change !== REMOVED;

/** percent formats part/total with one decimal; 0/3 is a valid '0.0%'; only an undefined ratio (no total) is an em dash. */
export function percent(r: Ratio): string {
  if (r.total <= 0) return '—';
  return `${((r.part / r.total) * 100).toFixed(1)}%`;
}

/** Unique directed connections: duplicates by from/to/kind collapse, observed wins. */
export function uniqueConnections(edges: Edge[]): Edge[] {
  const out = new Map<string, Edge>();
  for (const e of edges) {
    if (e.kind === PERMISSION_KIND || !live(e.change)) continue;
    const id = JSON.stringify([e.from, e.to, e.kind]);
    const seen = out.get(id);
    if (!seen || (!seen.observed && e.observed)) out.set(id, e);
  }
  return [...out.values()];
}

function permissionCount(edges: Edge[]): number {
  const ids = new Set<string>();
  for (const e of edges) {
    if (e.kind === PERMISSION_KIND && live(e.change)) ids.add(JSON.stringify([e.from, e.to]));
  }
  return ids.size;
}

/** isDynamoDB: engine/platform detail (any case) or an AWS DynamoDB ARN. */
export function isDynamoDB(n: Info): boolean {
  if (n.key.toLowerCase().startsWith('arn:aws:dynamodb:') || (n.id ?? '').toLowerCase().startsWith('arn:aws:dynamodb:')) return true;
  return n.details.some(d => ENGINE_LABELS.has(d.label.toLowerCase()) && d.value.trim().toLowerCase() === DYNAMODB);
}

function ancestry(byId: Map<string, Box>, id: string): Box[] {
  const chain: Box[] = [];
  for (let cur = byId.get(id), i = 0; cur && i < 16; cur = cur.parent ? byId.get(cur.parent) : undefined, i++) chain.push(cur);
  return chain;
}

/** analyze reads the whole scene, whatever the viewer filters or hides. */
export function analyze(scene: Scene, gaps: Gap[] = []): QualityReport {
  const boxes = scene.boxes ?? [];
  const nodes = scene.nodes ?? [];
  const edges = scene.edges ?? [];

  // Resources: hidden nodes and box.info count; no synthetic containers.
  const all = new Map<string, boolean>();
  for (const info of [...nodes, ...boxes.map(b => b.info)]) {
    if (!info || !live(info.change)) continue;
    const id = JSON.stringify([info.kind, info.key]);
    all.set(id, (all.get(id) ?? false) || info.origin === OBSERVED || info.origin === NAMED);
  }
  const resources: Ratio = { part: [...all.values()].filter(Boolean).length, total: all.size };

  const unique = uniqueConnections(edges);
  const connections: Ratio = { part: unique.filter(e => e.observed).length, total: unique.length };

  const counts = new Map<string, number>();
  for (const e of unique) counts.set(e.via ?? '', (counts.get(e.via ?? '') ?? 0) + 1);
  const evidence = [...counts].map(([via, count]) => ({ via, count })).sort((a, b) => b.count - a.count || a.via.localeCompare(b.via));

  const levels = countByLevel(unique);
  levels[EvidenceLevel.Permission] += permissionCount(edges);

  // Titles for review rows: nodes first, then box infos, then box titles.
  const refs = new Map<string, ResourceRef>();
  for (const b of boxes) refs.set(b.id, { key: b.id, title: b.info?.title ?? b.title, kind: b.info?.kind ?? b.kind });
  for (const b of boxes) if (b.info) refs.set(b.info.key, { key: b.info.key, title: b.info.title, kind: b.info.kind });
  for (const n of nodes) refs.set(n.key, { key: n.key, title: n.title, kind: n.kind });
  const ref = (key: string): ResourceRef => refs.get(key) ?? { key, title: key, kind: '' };

  const connected = new Set<string>();
  for (const e of unique) { connected.add(e.from); connected.add(e.to); }

  const boxById = new Map(boxes.map(b => [b.id, b]));
  const seen = new Set<string>();
  const unconnected: ResourceRef[] = [];
  const placement: ResourceRef[] = [];
  for (const n of nodes) {
    const id = JSON.stringify([n.kind, n.key]);
    if (n.hidden || !live(n.change) || seen.has(id)) continue;
    seen.add(id);
    if (!STRUCTURAL_KINDS.has(n.kind) && !connected.has(n.key)) unconnected.push(ref(n.key));
    if (VPC_KINDS.has(n.kind) && !n.subnets?.length && !isDynamoDB(n)) {
      const chain = ancestry(boxById, n.box);
      const root = chain[chain.length - 1];
      if (root?.provider === VPC_PROVIDER && !chain.some(b => NETWORK_BOXES.has(b.kind))) placement.push(ref(n.key));
    }
  }

  const manual = unique.filter(e => !e.observed).map(e => ({ from: ref(e.from), to: ref(e.to), kind: e.kind, via: e.via ?? '' }));

  return { resources, connections, permissions: permissionCount(edges), evidence, levels, unconnected, placement, manual, gaps };
}
