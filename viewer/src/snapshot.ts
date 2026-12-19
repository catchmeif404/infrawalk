import * as v from 'valibot';
import type { Document, Scene } from './types.ts';

export const maxFileBytes = 32 * 1024 * 1024;
const text = v.string();
const optional = v.optional(text);
const key = v.pipe(
  text,
  v.nonEmpty(),
  v.maxLength(4096),
  v.check((s) => !s.includes('\0')),
);
const word = v.pipe(
  text,
  v.regex(/^[a-z][a-z0-9_-]*$/),
  v.check((s) => !Object.hasOwn(Object.prototype, s)),
);
const list = v.optional(v.array(text));
const change = v.optional(v.picklist(['', 'added', 'removed', 'moved']));
const rule = v.object({
  protocol: text,
  ports: text,
  from: optional,
  fromKey: optional,
  cidr: optional,
  description: optional,
});
const rules = v.nullable(v.array(rule));
const info = v.object({
  key,
  kind: word,
  title: text,
  id: optional,
  system: optional,
  change,
  origin: v.picklist(['observed', 'named', 'written']),
  details: v.array(v.object({ label: text, value: text })),
  subnets: list,
  notes: list,
  inbound: v.optional(v.array(rule)),
  health: v.optional(v.picklist(['', 'ok', 'pending', 'failed'])),
  securityGroups: v.optional(v.array(v.object({ key, title: text, inbound: rules }))),
  credentials: v.optional(v.object({ taskRole: optional, executionRole: optional, secrets: list })),
});
const box = v.object({
  id: key,
  title: text,
  parent: optional,
  provider: optional,
  info: v.optional(info),
  change,
  kind: v.picklist(['account', 'project', 'vpc', 'subnet', 'public', 'private', 'cluster', 'global', 'outside']),
});
const node = v.object({ ...info.entries, box: text, hidden: v.optional(v.boolean()) });
const edge = v.object({
  id: key,
  from: key,
  to: key,
  kind: word,
  hosts: list,
  via: optional,
  note: optional,
  evidence: optional,
  observed: v.boolean(),
  change,
});

// Allow-list a single map. Session tokens, server paths, edit capabilities and
// sibling work spaces have no representation in the portable file.
const snapshot = v.object({
  format: v.literal('infrawalk'),
  version: v.literal(1),
  title: text,
  systems: v.array(v.object({ name: text, title: text, color: v.pipe(text, v.regex(/^(?:#[a-fA-F0-9]{6})?$/)) })),
  scene: v.object({
    name: text,
    title: text,
    description: optional,
    boxes: v.pipe(v.array(box), v.maxLength(5000)),
    nodes: v.pipe(v.array(node), v.maxLength(20000)),
    edges: v.pipe(v.array(edge), v.maxLength(50000)),
  }),
  incomplete: v.boolean(),
});

function checked(input: unknown) {
  const file = v.parse(snapshot, input, { abortEarly: true });
  const { boxes, nodes, edges } = file.scene;
  const parents = new Map(boxes.map((b) => [b.id, b.parent]));
  const keys = new Set([...parents.keys(), ...nodes.map((n) => n.key)]);
  if (keys.size !== boxes.length + nodes.length) throw new Error('Duplicate key');
  for (const b of boxes) {
    let depth = 0;
    for (let p = b.parent; p; p = parents.get(p)) {
      if (!parents.has(p) || ++depth > 16) throw new Error('Invalid hierarchy');
    }
  }
  if (nodes.some((n) => n.box && !parents.has(n.box)) || edges.some((e) => !keys.has(e.from) || !keys.has(e.to))) {
    throw new Error('Missing reference');
  }
  return file;
}

export function exportMap(doc: Document, scene: Scene) {
  const systems = new Set([...scene.nodes.map((n) => n.system), ...scene.boxes.map((b) => b.info?.system)]);
  const file = checked({
    format: 'infrawalk',
    version: 1,
    title: scene.title || doc.title,
    systems: (doc.systems ?? []).filter((s) => systems.has(s.name)),
    scene,
    incomplete: Boolean(scene.errors?.length || doc.warnings || doc.errors.length || doc.gaps?.length),
  });
  const blob = new Blob([JSON.stringify(file, null, 2)], { type: 'application/json' });
  if (blob.size > maxFileBytes) throw new Error('Map too large');
  return blob;
}

export function importMap(json: string): Document {
  const file = checked(JSON.parse(json));
  return {
    title: file.title,
    current: { ...file.scene, name: 'current' },
    systems: file.systems,
    targets: [],
    errors: [],
    warnings: file.incomplete ? 1 : 0,
    editable: false,
  };
}

export function mcpSetup(command: string, directory: string, client: string, readOnly: boolean) {
  const slug = directory
    .split(/[\\/]/)
    .filter(Boolean)
    .at(-1)
    ?.replace(/[^A-Za-z0-9_-]+/g, '-')
    .slice(0, 40);
  const name = 'infrawalk-' + (slug || 'map');
  const args = ['mcp', ...(readOnly ? ['--read-only'] : []), directory];
  if (client === 'json') return JSON.stringify({ mcpServers: { [name]: { command, args } } }, null, 2);
  const quote = (s: string) => "'" + s.replaceAll("'", "'\\''") + "'";
  const cli = client === 'claude' ? 'claude' : 'codex';
  return [cli, 'mcp', 'add', name, '--', quote(command), ...args.slice(0, -1), quote(directory)].join(' ');
}
