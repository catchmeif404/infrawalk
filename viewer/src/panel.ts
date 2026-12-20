// The right panel (docs/PANEL.md): one frame for three screens. Nothing
// selected shows the map; a box shows what it holds; a resource shows what
// it is, whether it is healthy, what it connects to, then the details.
// Important first, people's words instead of attribute names, empty sections
// not drawn, and every name is a link (data-go) back into the map.

import { consoleURL } from './console';
import { handEdgeName } from './edit';
import { apiRoutes, traceSelection } from './routes';
import { iconKind } from './sculpt';
import { glyph } from './glyph';
import { currentLang, t } from './i18n';
import { gradeEdge, LEVEL_LABEL, normalizeVia, REASON_TEXT } from './evidence';
import type { Box, Detail, Document, Edge, Gap, Info, Node, Rule, Scene } from './types';

/** What the panel needs from the map. */
export interface PanelContext {
  doc: Document;
  scene: Scene;
  source: Scene;
  imported: boolean;
  focus: string;
  selected: string;
  hiddenKinds: Set<string>;
  edgeColor: (kind: string) => string;
  nodeColor: (kind: string) => string;
  edgeInView: (e: Edge) => boolean;
  ancestors: (boxId: string) => string[];
  inside: (boxId: string, focus: string) => boolean;
  boxKindLabel: (b: Box) => string;
  /** The server accepts edits (serve --edit). */
  editable: boolean;
  /** Edit mode is on and the current state (not a target) is shown. */
  editing: boolean;
  /** Edit mode is on but a target is shown. */
  editingTarget: boolean;
  /** Edit mode is on and a work space is shown. */
  editingSpace: boolean;
}

// Most rows listed in one section before "and N more".
const LIST_LIMIT = 40;
// Most failed resources named under "Check".
const ATTENTION_LIMIT = 5;

// Key facts per kind, in order. Everything else stays under "All details".
const KEY_FIELDS: Record<string, string[]> = {
  service: ['platform', 'image', 'desired', 'status'],
  function: ['platform', 'runtime', 'status'],
  website: ['platform', 'status'],
  instance: ['instance_type', 'status', 'public'],
  database: ['platform', 'engine', 'version', 'class', 'public'],
  cache: ['platform', 'engine', 'version', 'node_type'],
  load_balancer: ['scheme'],
  bucket: ['region', 'public_access_blocked'],
  dns_record: ['record', 'type', 'points_to', 'value'],
  role: ['trusted_by'],
  subnet: ['cidr', 'az', 'internet'],
  vpc: ['cidr', 'region'],
  project: ['platform', 'region', 'status'],
  account: ['provider', 'aws_account_id', 'alias', 'regions'],
  resource: ['type', 'region', 'platform'],
  kv: ['platform'],
  queue: ['platform'],
  external: ['provider', 'url'],
  security_group: ['description'],
  nat: ['public_ips'],
};

// Attributes the panel shows in their own place (location, addresses).
const PLACED = new Set(['vpc', 'cluster', 'project', 'account', 'subnet', 'routes', 'url', 'dns_name']);

// Kinds the AWS inventory only lists (see internal/mcpserver listedKinds).
const LISTED_KINDS = new Set(['resource', 'function', 'queue', 'database', 'cache', 'kv']);

const esc = (s: unknown) => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);

export function renderPanel(ctx: PanelContext): string {
  const key = ctx.selected || ctx.focus;
  const node = ctx.scene.nodes.find(n => n.key === key);
  if (node) return resourcePanel(ctx, node);
  const box = ctx.scene.boxes.find(b => b.id === key);
  if (box) return boxPanel(ctx, box);
  return mapPanel(ctx);
}

// ── shared parts ────────────────────────────────────────────────────────────

function titleOf(ctx: PanelContext, key: string): string {
  const n = ctx.source.nodes.find(x => x.key === key);
  if (n) return n.title;
  const b = ctx.scene.boxes.find(x => x.id === key);
  if (b) return b.info ? b.title : ctx.boxKindLabel(b);
  return key;
}

const link = (ctx: PanelContext, key: string, text?: string) =>
  `<button class="link" data-go="${esc(key)}">${esc(text ?? titleOf(ctx, key))}</button>`;

function section(title: string, body: string, count?: number, cls = ''): string {
  if (!body) return '';
  const n = count === undefined ? '' : `<span class="cnt">${count}</span>`;
  return `<section class="ps ${cls}"><h3>${title}${n}</h3>${body}</section>`;
}

function chip(text: string, cls = '', color = ''): string {
  const style = color ? ` style="--c:${esc(color)}"` : '';
  return `<span class="chip ${cls}"${style}>${esc(text)}</span>`;
}

// path is the boxes above key, each a link: demo-prod › Main VPC › Core cluster.
function path(ctx: PanelContext, boxId: string): string {
  const ids = boxId ? ctx.ancestors(boxId) : [];
  const parts = [link(ctx, '', t().home), ...ids.map(id => link(ctx, id))];
  return `<nav class="path">${parts.join('<span>›</span>')}</nav>`;
}

function nodesIn(ctx: PanelContext, boxId: string): Node[] {
  return ctx.scene.nodes.filter(n => !n.hidden && n.change !== 'removed' && ctx.inside(n.box, boxId));
}

function stats(ctx: PanelContext, boxId: string): string {
  const tr = t();
  const nodes = nodesIn(ctx, boxId);
  const edges = ctx.scene.edges.filter(ctx.edgeInView);
  const failed = nodes.filter(n => n.health === 'failed').length;
  const accounts = ctx.scene.boxes.filter(b => b.kind === 'account' && b.change !== 'removed' && ctx.inside(b.id, boxId)).length;
  const parts = [
    !boxId && accounts ? tr.statAccounts(accounts) : '',
    tr.statResources(nodes.length),
    tr.statConnections(edges.length),
    failed ? `<b class="bad">${esc(tr.failedCount(failed))}</b>` : '',
  ].filter(Boolean);
  return `<p class="pstats">${parts.join(' · ')}</p>`;
}

// attention lists what needs a look inside boxId: failed deployments,
// sources that could not read everything, resources only listed by sync.
function attention(ctx: PanelContext, boxId: string): string {
  const tr = t();
  const nodes = nodesIn(ctx, boxId);
  const rows: string[] = [];
  const failed = nodes.filter(n => n.health === 'failed');
  if (failed.length) {
    const names = failed.slice(0, ATTENTION_LIMIT).map(n => link(ctx, n.key)).join(', ');
    const more = failed.length > ATTENTION_LIMIT ? ` ${esc(tr.more(failed.length - ATTENTION_LIMIT))}` : '';
    rows.push(`<li><span class="dot bad"></span><b>${esc(tr.checkFailed(failed.length))}</b> ${names}${more}</li>`);
  }
  // A work space is drawn, not synced: the current map's sync gaps do not apply.
  const gaps = ctx.scene.kind === 'space' ? [] : (ctx.doc.gaps ?? []).filter(g => !boxId || (g.account && (g.account === boxId || ctx.inside(g.account, boxId) || ctx.ancestors(boxId).includes(g.account))));
  for (const g of gaps) {
    const where = g.account ? link(ctx, g.account, `${g.type} “${g.source}”`) : esc(`${g.type} “${g.source}”`);
    rows.push(`<li><span class="dot warn"></span><b>${esc(tr.checkGap)}</b> ${where}<small>${esc(g.skipped.join(' · '))}</small></li>`);
  }
  // Only the AWS inventory leaves resources merely listed; plugins place
  // what they read (a Cloudflare KV namespace belongs to its account).
  const aws = new Set(ctx.scene.boxes.filter(b => b.kind === 'account' && (!b.provider || b.provider === 'aws')).map(b => b.id));
  const globals = new Set(ctx.scene.boxes.filter(b => b.kind === 'global' && aws.has(b.parent ?? '')).map(b => b.id));
  const listed = nodes.filter(n => LISTED_KINDS.has(n.kind) && globals.has(n.box) && n.origin === 'observed');
  if (listed.length) rows.push(`<li><span class="dot info"></span><b>${esc(tr.checkListed(listed.length))}</b><small>${esc(tr.checkListedHint)}</small></li>`);
  return section(`⚠ ${tr.check}`, rows.length ? `<ul class="att">${rows.join('')}</ul>` : '', rows.length, 'attn');
}

function boxList(ctx: PanelContext, parent: string): string {
  const tr = t();
  const kids = ctx.scene.boxes.filter(b => (b.parent ?? '') === parent);
  if (!kids.length) return '';
  const rows = kids.map(b => {
    const nodes = nodesIn(ctx, b.id);
    const failed = nodes.filter(n => n.health === 'failed').length;
    const gap = ctx.scene.kind !== 'space' && (ctx.doc.gaps ?? []).some(g => g.account === b.id);
    return `<li>${b.info ? chip(ctx.boxKindLabel(b), 'kind') : ''}${link(ctx, b.id)}<span class="cnt">${nodes.length}</span>` +
      `${failed ? chip(tr.failedCount(failed), 'bad') : ''}${gap ? chip(tr.gapBadge, 'warn') : ''}</li>`;
  });
  return section(tr.boxes, `<ul class="rows">${rows.join('')}</ul>`, kids.length);
}

function directNodes(ctx: PanelContext, boxId: string): string {
  const tr = t();
  const nodes = ctx.scene.nodes.filter(n => !n.hidden && n.box === boxId);
  if (!nodes.length) return '';
  const rows = nodes.slice(0, LIST_LIMIT).map(n =>
    `<li><span class="dot" style="--c:${esc(ctx.nodeColor(iconKind(n)))}"></span>${link(ctx, n.key)}<span class="muted">${esc(tr.kind[n.kind] ?? n.kind)}</span>` +
    `${n.health === 'failed' ? chip(tr.health.failed, 'bad') : ''}</li>`);
  if (nodes.length > LIST_LIMIT) rows.push(`<li class="muted">${esc(tr.more(nodes.length - LIST_LIMIT))}</li>`);
  return section(tr.resources, `<ul class="rows">${rows.join('')}</ul>`, nodes.length);
}

// connectionsByKind is the map-wide list: one row per kind, opened to its
// connections, unticked to hide them on the map.
function connectionsByKind(ctx: PanelContext): string {
  const tr = t();
  const byKind = new Map<string, Edge[]>();
  for (const e of ctx.scene.edges.filter(ctx.edgeInView)) byKind.set(e.kind, [...(byKind.get(e.kind) ?? []), e]);
  if (!byKind.size) return '';
  const kinds = [...byKind.keys()].sort((a, b) => byKind.get(b)!.length - byKind.get(a)!.length);
  const total = [...byKind.values()].reduce((s, l) => s + l.length, 0);
  const groups = kinds.map(kind => {
    const list = byKind.get(kind)!;
    const rows = list.slice(0, LIST_LIMIT).map(e => `<li>${link(ctx, e.from)} → ${link(ctx, e.to)}${e.via ? ` <small>${esc(viaLabel(e.via))}</small>` : ''}${evidenceDetails(e)}</li>`).join('');
    const more = list.length > LIST_LIMIT ? `<li><small>${esc(tr.more(list.length - LIST_LIMIT))}</small></li>` : '';
    return `<details class="ek"><summary><input type="checkbox" data-kind="${esc(kind)}"${ctx.hiddenKinds.has(kind) ? '' : ' checked'}>` +
      `<span class="swatch" style="background:${esc(ctx.edgeColor(kind))}"></span>${esc(tr.edgeKind[kind] ?? kind)} <small>${list.length}</small></summary><ul>${rows}${more}</ul></details>`;
  });
  return section(tr.connections, `<p class="muted">${tr.connectionsHint}</p>${groups.join('')}`, total);
}

function legend(ctx: PanelContext): string {
  const used = new Set(ctx.scene.nodes.map(n => n.system));
  const systems = (ctx.doc.systems ?? []).filter(s => ctx.scene.kind !== 'space' || used.has(s.name));
  if (!systems.length) return '';
  return section(t().system, `<p class="legend">${systems.map(s => `<span><i style="background:${esc(s.color)}"></i>${esc(s.title || s.name)}</span>`).join('')}</p>`);
}

// evidenceDetails shows the evidence level of a link as a keyboard-reachable
// disclosure: the compact label is the summary, the reason and raw text open below.
function evidenceDetails(e: Edge): string {
  const g = gradeEdge(e);
  const lang = currentLang();
  const label = LEVEL_LABEL[g.level][lang];
  const raw = [e.evidence, e.note].filter(Boolean).map(x => `<p class="evraw">${esc(x as string)}</p>`).join('');
  return `<details class="evd ev-${g.level}"><summary><span class="evl">${esc(label)}</span></summary>` +
    `<div class="evbody"><p>${esc(REASON_TEXT[g.reason][lang])}</p>${raw}</div></details>`;
}

function viaLabel(via: string): string {
  const v = normalizeVia(via);
  return t().viaName[v] ?? via;
}

// fact renders one attribute in people's words.
function fact(d: Detail, all: Detail[]): [string, string] | null {
  const tr = t();
  let value = d.value;
  switch (d.label) {
    case 'version': return null; // shown with the engine
    case 'engine': {
      const v = all.find(x => x.label === 'version')?.value;
      value = v ? `${d.value} ${v}` : d.value;
      break;
    }
    case 'public':
      value = d.value === 'true' ? tr.yes : tr.no;
      break;
    case 'public_access_blocked':
    case 'internet':
      value = d.value === 'true' ? tr.yes : tr.no;
      break;
    case 'scheme':
      value = d.value === 'internet-facing' ? tr.publicFacing : d.value === 'internal' ? tr.internal : d.value;
      break;
  }
  return [tr.attr[d.label] ?? d.label, value];
}

function facts(info: Info): string {
  const want = KEY_FIELDS[info.kind] ?? [];
  const rows = want.map(name => info.details.find(d => d.label === name)).filter((d): d is Detail => !!d)
    .map(d => fact(d, info.details)).filter((r): r is [string, string] => !!r && r[1] !== '');
  if (!rows.length) return '';
  return `<dl class="kv">${rows.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('')}</dl>`;
}

function allDetails(info: Info): string {
  if (!info.details.length) return '';
  const tr = t();
  const rows = info.details.map(d => `<dt>${esc(d.label)}</dt><dd>${esc(d.value)}</dd>`).join('');
  return `<details class="more"><summary>${esc(tr.allDetails)} <span class="cnt">${info.details.length}</span></summary><dl class="kv raw">${rows}</dl></details>`;
}

function addresses(info: Info): string {
  const want = new Set(['routes', 'url']);
  if (info.kind === 'load_balancer' && info.details.some(d => d.label === 'scheme' && d.value === 'internet-facing')) want.add('dns_name');
  const hosts = info.details.filter(d => want.has(d.label)).flatMap(d => d.value.split(/[\s,]+/))
    .filter(v => /^[a-z0-9*][\w.*-]*\.[a-z]{2,}(\/\S*)?$/i.test(v.replace(/^https?:\/\//, '')));
  if (!hosts.length) return '';
  const href = (v: string) => (/^https?:\/\//.test(v) ? v : `https://${v.replace(/\/\*$/, '')}`);
  const rows = [...new Set(hosts)].map(h => `<li>${h.includes('*') ? `<code>${esc(h)}</code>` : `<a href="${esc(href(h))}" target="_blank" rel="noopener noreferrer">${esc(h)} ↗</a>`}</li>`);
  return section(t().addresses, `<ul class="addr">${rows.join('')}</ul>`);
}

function rules(ctx: PanelContext, list: Rule[] | null | undefined): string {
  const tr = t();
  if (!list?.length) return `<p class="muted">${tr.noInbound}</p>`;
  return `<ul class="rules">${list.map(r => {
    const src = r.fromKey ? link(ctx, r.fromKey, r.from) : esc(r.from ?? r.cidr ?? '');
    const desc = r.description ? ` <small>${esc(r.description)}</small>` : '';
    return `<li><code>${esc(r.protocol)} ${esc(r.ports)}</code> ← ${src}${desc}</li>`;
  }).join('')}</ul>`;
}

function access(ctx: PanelContext, info: Info): string {
  const tr = t();
  let body = '';
  for (const g of info.securityGroups ?? []) body += `<div class="sg">${link(ctx, g.key, g.title)}${rules(ctx, g.inbound)}</div>`;
  if (info.kind === 'security_group') body += `<div class="sg">${rules(ctx, info.inbound)}</div>`;
  const c = info.credentials;
  if (c) {
    const rows: string[] = [];
    if (c.taskRole) rows.push(`<dt>${tr.taskRole}</dt><dd><code>${esc(c.taskRole)}</code></dd>`);
    if (c.executionRole) rows.push(`<dt>${tr.executionRole}</dt><dd><code>${esc(c.executionRole)}</code></dd>`);
    if (c.secrets?.length) rows.push(`<dt>${tr.secrets}</dt><dd>${c.secrets.map(s => `<code>${esc(s)}</code>`).join(' ')}</dd>`);
    if (rows.length) body += `<dl class="kv">${rows.join('')}</dl>`;
  }
  return section(tr.access, body);
}

function connectionRows(ctx: PanelContext, list: Edge[], other: (e: Edge) => string): string {
  const tr = t();
  return `<ul class="conn">${list.map(e => {
    const why = [e.evidence, e.note].filter(Boolean).join(' · ');
    const change = e.change ? chip(tr.change[e.change], e.change) : '';
    const name = ctx.editing ? handEdgeName(e) : '';
    const remove = name ? `<button class="x" data-edit="remove_connection" data-name="${esc(name)}" title="${esc(tr.removeConnection)}" aria-label="${esc(tr.removeConnection)}">×</button>` : '';
    const arrow = e.kind === 'network_allow' ? (other(e) === e.to ? '→ ' : '← ') : '';
    return `<li title="${esc(why)}">${arrow}${chip(tr.edgeKind[e.kind] ?? e.kind, 'ekc', ctx.edgeColor(e.kind))}${link(ctx, other(e))}${change}` +
      `${e.via ? `<small>${esc(viaLabel(e.via))}</small>` : ''}${evidenceDetails(e)}${remove}</li>`;
  }).join('')}</ul>`;
}

function footer(info: Info | undefined): string {
  if (!info?.id && !info) return '';
  const tr = t();
  const id = info.id ? `<div class="pid"><code title="${esc(info.id)}">${esc(middle(info.id))}</code><button data-copy="${esc(info.id)}">${tr.copy}</button></div>` : '';
  return `<footer class="pfoot">${id}<small>${esc(tr.originLong[info.origin] ?? info.origin)}</small></footer>`;
}

// regionOf finds the region a resource lives in, for console links of IDs
// that carry none (vpc-…, subnet-…): its own region, else the nearest box's,
// else its account's first region.
function regionOf(ctx: PanelContext, info: Info, boxId: string): string {
  const own = info.details.find(d => d.label === 'region')?.value;
  if (own) return own;
  for (const id of [...ctx.ancestors(boxId)].reverse()) {
    const d = ctx.scene.boxes.find(b => b.id === id)?.info?.details ?? [];
    const r = d.find(x => x.label === 'region')?.value ?? d.find(x => x.label === 'regions')?.value.split(/[\s,]+/)[0];
    if (r) return r;
  }
  return '';
}

const PROVIDER_HOSTS: Array<[string, string]> = [['console.aws.amazon.com', 'AWS'], ['railway.com', 'Railway'], ['supabase.com', 'Supabase'], ['dash.cloudflare.com', 'Cloudflare']];

// actions is the row under the title: open in the provider console, copy the ID.
function actions(ctx: PanelContext, info: Info, boxId: string): string {
  if (!info.id) return '';
  const tr = t();
  const url = consoleURL(info.kind, info.id, regionOf(ctx, info, boxId));
  const name = PROVIDER_HOSTS.find(([h]) => url.includes(h))?.[1] ?? '';
  const open = url ? `<a class="btn primary" href="${esc(url)}" target="_blank" rel="noopener noreferrer">${esc(tr.openIn(name))} ↗</a>` : '';
  return `<div class="acts">${open}<button class="btn" data-copy="${esc(info.id)}">${esc(tr.copyID)}</button></div>`;
}

// middle shortens a long ID in the middle: arn:aws:ecs:…/demo-api.
function middle(s: string): string {
  return s.length > 48 ? `${s.slice(0, 22)}…${s.slice(-22)}` : s;
}

// ── the three screens ───────────────────────────────────────────────────────

// planSummary lists what a target changes: added, removed and moved
// resources and boxes, and added connections. In edit mode each row can be
// taken back out of the plan.
function planSummary(ctx: PanelContext): string {
  const tr = t();
  if (ctx.source.name === ctx.doc.current.name && ctx.source.kind !== 'space') return '';
  if (ctx.source.kind === 'space' && !ctx.source.compared) return '';
  type Row = { change: NonNullable<Info['change']>; key: string; kind: string; title: string; extra: string };
  const rows: Row[] = [];
  const before = new Map<string, string>();
  for (const n of ctx.doc.current.nodes) {
    before.set(n.key, n.box);
    if (n.id) before.set(n.id, n.box);
  }
  const location = (scene: Scene, id: string) => {
    const path: string[] = [];
    for (let b = scene.boxes.find(b => b.id === id); b && path.length < 16;) {
      path.unshift(b.info ? b.title : ctx.boxKindLabel(b));
      const parent = b.parent;
      b = scene.boxes.find(box => box.id === parent);
    }
    return esc(path.join(' › ') || tr.home);
  };
  for (const b of ctx.source.boxes) {
    if (b.change && b.info) rows.push({ change: b.change, key: b.id, kind: tr.kind[b.info.kind] ?? b.info.kind, title: b.title, extra: '' });
  }
  for (const n of ctx.source.nodes) {
    if (!n.change || n.hidden) continue;
    const extra = n.change === 'moved' ? `${location(ctx.doc.current, before.get(n.id || n.key) ?? before.get(n.key) ?? '')} → ${location(ctx.scene, n.box)}` : '';
    rows.push({ change: n.change, key: n.key, kind: tr.kind[n.kind] ?? n.kind, title: n.title, extra });
  }
  for (const e of ctx.source.edges) {
    if (e.change === 'added') rows.push({ change: 'added', key: e.id, kind: tr.edgeKind[e.kind] ?? e.kind, title: `${titleOf(ctx, e.from)} → ${titleOf(ctx, e.to)}`, extra: '' });
  }
  const count = (c: string) => rows.filter(r => r.change === c).length;
  const list = rows.map(r => {
    const name = r.key.startsWith('connection.') ? esc(r.title) : link(ctx, r.key, r.title);
    const undo = ctx.editingTarget && !r.key.startsWith('removed:') ? `<button class="x" data-edit="plan_undo" data-key="${esc(r.key)}" title="${esc(tr.planUndo)}" aria-label="${esc(tr.planUndo)}">×</button>` : '';
    return `<li>${chip(tr.change[r.change], r.change)}${chip(r.kind, 'kind')}${name}${undo}${r.extra ? `<small>${r.extra}</small>` : ''}</li>`;
  });
  const body = `<p class="pstats">${esc(tr.planCounts(count('added'), count('removed'), count('moved')))}</p>` +
    (list.length ? `<ul class="rows plan">${list.join('')}</ul>` : `<p class="muted">${esc(tr.planEmpty)}</p>`);
  const head = ctx.source.kind === 'space' ? tr.spaceCompared : `${tr.plan} · ${esc(ctx.source.title || ctx.source.name)}`;
  const move = ctx.editingTarget ? `<div class="acts"><button class="btn" data-edit="to_space">${esc(tr.toSpace)}</button></div>` : '';
  return section(head, body + move, rows.length, 'plan');
}

// planAddForm offers a new resource or box inside box, in the plan shown.
// ADD_KINDS puts the usual kinds first in the list; the server's placement
// decides which kinds a box can hold at all.
const ADD_KINDS = ['service', 'function', 'database', 'cache', 'queue', 'bucket', 'kv', 'load_balancer', 'cluster', 'instance', 'resource'];
function addKinds(ctx: PanelContext, boxKind: string): string[] {
  const allowed = ctx.doc.placement?.[boxKind] ?? ADD_KINDS;
  const rank = (k: string) => (ADD_KINDS.includes(k) ? ADD_KINDS.indexOf(k) : ADD_KINDS.length);
  return [...new Set(allowed)].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}

function planAddForm(ctx: PanelContext, boxKey: string, boxKind: string, op = 'plan_add', title = t().addHere): string {
  const tr = t();
  const kinds = addKinds(ctx, boxKind);
  if (!kinds.length) return '';
  const options = kinds.map(k => `<option value="${k}">${esc(tr.kind[k] ?? k)}</option>`).join('');
  return section(title, `<div class="addform" data-in="${esc(boxKey)}"><select class="add-kind">${options}</select>` +
    `<input class="add-title" maxlength="200" placeholder="${esc(tr.addTitle)}"><button class="btn" data-edit="${op}">${esc(tr.create)}</button></div>`);
}

function mapPanel(ctx: PanelContext): string {
  const tr = t();
  const space = ctx.scene.kind === 'space';
  const mode = ctx.imported ? tr.snapshot : ctx.editingSpace ? tr.spaceHint : ctx.editing ? tr.dragHint : ctx.editingTarget ? tr.planHint : ctx.editable ? tr.editHint : tr.readOnlyServe;
  return spaceHead(ctx) + (space ? `<header class="ph sub">${stats(ctx, '')}</header>` : `<header class="ph"><h2>${esc(ctx.doc.title || 'infrawalk')}</h2>${stats(ctx, '')}</header>`) +
    (ctx.editing && space && !ctx.scene.nodes.length ? `<p class="muted hint">${esc(tr.paletteHint)}</p>` : '') +
    planSummary(ctx) + attention(ctx, '') + boxList(ctx, '') + connectionsByKind(ctx) + legend(ctx) +
    `<p class="muted hint">${tr.pickHint} ${esc(mode)}</p>`;
}

// spaceHead names the work space shown: its title (a field in edit mode),
// what it is, and in edit mode a delete button.
function spaceHead(ctx: PanelContext): string {
  if (ctx.scene.kind !== 'space') return '';
  const tr = t();
  const title = ctx.scene.title || ctx.scene.name;
  const kind = chip(tr.space, 'kind');
  const what = `<p class="muted">${esc(ctx.scene.compared ? tr.spaceCompared : tr.spaceBlank)}${ctx.scene.description ? ` · ${esc(ctx.scene.description)}` : ''}</p>`;
  if (!ctx.editingSpace) return `<header class="ph space"><div class="chips">${kind}</div><h2>${esc(title)}</h2>${what}</header>`;
  return `<header class="ph space editing"><div class="chips">${kind}</div>` +
    `<label class="ed"><span>${esc(tr.renameSpace)}</span><input class="ed-title" data-edit="space_title" value="${esc(title)}" maxlength="120"></label>${what}` +
    `<div class="acts"><button class="btn danger" data-edit="delete_space">${esc(tr.deleteSpace)}</button></div></header>`;
}

// ── edit mode ───────────────────────────────────────────────────────────────

// editHead replaces the title with a field for the name, and adds the system
// and "put back" controls. Each control names its edit in data-edit.
function editHead(ctx: PanelContext, info: Info): string {
  const tr = t();
  const used = new Set(ctx.scene.nodes.map(n => n.system));
  const systems = (ctx.doc.systems ?? []).filter(s => ctx.scene.kind !== 'space' || used.has(s.name));
  const options = [`<option value="">${esc(tr.systemNone)}</option>`,
    ...systems.map(s => `<option value="${esc(s.name)}"${s.name === info.system ? ' selected' : ''}>${esc(s.title || s.name)}</option>`)];
  const unplace = info.placedByHand ? `<button class="btn" data-edit="unplace">${esc(tr.unplace)}</button>` : '';
  return `<label class="ed"><span>${esc(tr.nameLabel)}</span><input class="ed-title" data-edit="title" value="${esc(info.title)}" maxlength="200"></label>` +
    `<label class="ed"><span>${esc(tr.system)}</span><select data-edit="system">${options.join('')}</select></label>${unplace}`;
}

function editNotes(info: Info): string {
  const tr = t();
  const names = info.noteNames ?? [];
  const rows = (info.notes ?? []).map((n, i) =>
    `<div class="note">${esc(n)}${names[i] ? `<button class="x" data-edit="remove_note" data-name="${esc(names[i])}" title="${esc(tr.removeNote)}" aria-label="${esc(tr.removeNote)}">×</button>` : ''}</div>`);
  const add = `<textarea class="ed-note" rows="2" maxlength="2000" placeholder="${esc(tr.notePlaceholder)}"></textarea>` +
    `<button class="btn" data-edit="note">${esc(tr.addNote)}</button>`;
  return section(tr.notes, rows.join('') + add, rows.length || undefined);
}

function boxPanel(ctx: PanelContext, box: Box): string {
  const tr = t();
  const info = box.info;
  const chips = [chip(ctx.boxKindLabel(box), 'kind')];
  if (info?.change) chips.push(chip(tr.change[info.change], info.change));
  // In edit mode a box (VPC, cluster, account …) is renamed like a resource.
  const editing = ctx.editing && !!info && info.change !== 'removed' && ctx.selected === box.id;
  const head = editing && info ? editHead(ctx, info) : `<h2>${esc(info ? box.title : ctx.boxKindLabel(box))}</h2>`;
  let html = `<header class="ph${editing ? ' editing' : ''}">${path(ctx, box.parent ?? '')}${head}` +
    `<div class="chips">${chips.join('')}</div>${stats(ctx, box.id)}${info ? actions(ctx, info, box.id) : ''}</header>`;
  if (editing && info) html += editNotes(info);
  else if (info?.notes?.length) html += section(tr.notes, info.notes.map(n => `<div class="note">${esc(n)}</div>`).join(''));
  if (ctx.editingTarget && info) html += planAddForm(ctx, box.id, info.kind);
  if (ctx.editing && info && info.change !== 'removed') html += planAddForm(ctx, box.id, info.kind, 'add', t().addInBox);
  if (ctx.editingSpace && info && info.change !== 'removed') html += section(t().space, `<div class="acts"><button class="btn danger" data-edit="remove_resource">${esc(t().removeResource)}</button></div>`);
  if (box.kind === 'subnet') {
    const shared = ctx.scene.nodes.filter(n => !n.hidden && n.change !== 'removed' &&
      n.subnets?.includes(box.id) && !ctx.inside(n.box, box.id));
    html += section(tr.subnetUsers, shared.length ? `<ul class="rows">${shared.map(n => `<li>${link(ctx, n.key)}</li>`).join('')}</ul>` : '', shared.length);
  }
  html += attention(ctx, box.id) + boxList(ctx, box.id) + directNodes(ctx, box.id) + connectionsByKind(ctx);
  if (info) html += section(tr.boxInfo, facts(info) + allDetails(info)) + footer(info);
  return html;
}

function pathDetails(ctx: PanelContext, key: string): string {
  const tr = t();
  const { downstream, permissions } = traceSelection(ctx.scene, key, ctx.hiddenKinds);
  function rows(edges: Edge[]) {
    if (!edges.length) return '';
    const items = edges.map(e => {
      const tag = chip(tr.edgeKind[e.kind] ?? e.kind, 'ekc', ctx.edgeColor(e.kind));
      return `<li>${tag}<div>${link(ctx, e.from)} → ${link(ctx, e.to)}</div></li>`;
    });
    return `<ul class="conn path-edges">${items.join('')}</ul>`;
  }
  const calls = [...downstream].filter(e => e.kind !== 'deploy');
  const deploys = [...downstream].filter(e => e.kind === 'deploy');
  let body = section(tr.downstream, rows(calls), calls.length);
  body += section(tr.deploySources, rows(deploys), deploys.length);
  if (permissions.size) {
    const checked = ctx.hiddenKinds.has('network_allow') ? '' : ' checked';
    const toggle = `<label class="access-toggle"><input type="checkbox" data-kind="network_allow"${checked}> ${tr.showAccess}</label>`;
    body += section(tr.edgeKind.network_allow, toggle +
      `<details class="more"><summary>${tr.permissionHint}</summary>${rows([...permissions])}</details>`, permissions.size);
  }
  return body;
}

function resourcePanel(ctx: PanelContext, node: Node): string {
  const tr = t();
  const info: Info = node;
  const model = iconKind(info);
  const chips = [chip(tr.kind[info.kind] ?? info.kind, 'kind', ctx.nodeColor(model))];
  if (info.health) chips.push(chip(tr.health[info.health], info.health));
  const sys = ctx.doc.systems?.find(s => s.name === info.system);
  if (sys) chips.push(chip(sys.title || sys.name, 'sys', sys.color));
  if (info.change) chips.push(chip(tr.change[info.change], info.change));
  const ghost = info.change === 'removed' && ctx.scene.kind === 'space';
  const editing = ctx.editing && !ghost;
  const head = editing ? editHead(ctx, info) : `<h2 class="resource"><span style="--c:${esc(ctx.nodeColor(model))}">${glyph(model, 24)}</span>${esc(info.title)}</h2>`;
  let html = `<header class="ph${editing ? ' editing' : ''}">${path(ctx, node.box)}${head}<div class="chips">${chips.join('')}</div>${actions(ctx, info, node.box)}</header>`;
  if (editing) {
    html += `<button class="btn connect" data-connect>${glyph('link')}${tr.connectAction}</button>` + editNotes(info);
  }
  if (editing && ctx.editingSpace) html += section(tr.space, `<div class="acts"><button class="btn danger" data-edit="remove_resource">${esc(tr.removeResource)}</button></div>`);
  if (ctx.editingTarget) {
    const btn = info.change
      ? `<button class="btn" data-edit="plan_undo" data-key="${esc(info.key)}">${esc(tr.planUndo)}</button>`
      : `<button class="btn" data-edit="plan_remove">${esc(tr.planRemove)}</button>`;
    html += section(tr.plan, `<div class="acts">${btn}</div>`);
  }
  const gaps: Gap[] = (ctx.doc.gaps ?? []).filter(g => g.account === info.key);
  if (gaps.length) html += section(`⚠ ${tr.gapTitle}`, `<div class="gap"><ul>${gaps.flatMap(g => g.skipped.map(s => `<li>${esc(s)}</li>`)).join('')}</ul><small>${esc(tr.gapHint)}</small></div>`);

  if (node.kind === 'service') {
    const { websites } = traceSelection(ctx.scene, node.key, ctx.hiddenKinds);
    const rows = websites.map(({ website, host, balancer }) => {
      const via = balancer ? link(ctx, balancer) + ' → ' : '';
      return `<li>${link(ctx, website)}<div>${esc(host)}</div>${via}${esc(node.title)}</li>`;
    });
    if (rows.length) html += section(tr.callingWebsites, `<ul class="api-paths calling-sites">${rows.join('')}</ul>`, rows.length);
  }
  if (node.kind === 'website') {
    const paths = apiRoutes(ctx.source, node.key);
    const rows = paths.map(({host, dns, endpoint, forwards}) => {
      const address = dns.length ? link(ctx, dns[0].from, host) : esc(host);
      const targets = forwards.map(e => link(ctx, e.to)).join(', ');
      return `<li><div>${address}</div>${link(ctx, endpoint.to)}${targets ? ' → ' + targets : ''}</li>`;
    });
    if (rows.length) html += section(tr.apiPaths, `<ul class="api-paths">${rows.join('')}</ul>`, rows.length);
  }
  if (node.kind === 'website' || node.kind === 'load_balancer' || node.kind === 'dns_record') {
    html += pathDetails(ctx, node.key);
  }
  if (node.subnets?.length) {
    const rows = node.subnets.map(id => `<li>${link(ctx, id)}</li>`);
    html += section(tr.subnets, `<ul class="rows">${rows.join('')}</ul>`, rows.length);
  }
  const related = ctx.scene.edges.filter(e => e.from === info.key || e.to === info.key);
  let hasDomains = false;
  if (ctx.source !== ctx.scene) {
    const incoming = new Set(ctx.source.edges.filter(e => e.to === node.key).map(e => e.from));
    const domains = ctx.source.nodes.filter(n => n.kind === 'dns_record' && incoming.has(n.key));
    if (domains.length) {
      hasDomains = true;
      const rows = domains.map(n => {
        const record = n.details.find(d => d.label === 'record')?.value || n.title;
        return `<li>${link(ctx, n.key, record)}</li>`;
      });
      html += section(tr.domains, `<ul class="rows">${rows.join('')}</ul>`, rows.length);
    }
  }
  const out = related.filter(e => e.from === info.key && e.kind !== 'network_allow');
  const inc = related.filter(e => e.to === info.key && e.kind !== 'network_allow');
  const accessOnly = related.filter(e => e.kind === 'network_allow');
  if (!hasDomains && !out.length && !inc.length) html += section(tr.connections, `<p class="muted">${tr.noConnections}</p>`);
  html += section(`<span aria-hidden="true">↗︎</span>${tr.outgoing}`, out.length ? connectionRows(ctx, out, e => e.to) : '', out.length);
  html += section(`<span aria-hidden="true">↙︎</span>${tr.incoming}`, inc.length ? connectionRows(ctx, inc, e => e.from) : '', inc.length);
  if (accessOnly.length) {
    const toggle = `<label class="access-toggle"><input type="checkbox" data-kind="network_allow"${ctx.hiddenKinds.has('network_allow') ? '' : ' checked'}> ${tr.showAccess}</label>`;
    html += section(tr.edgeKind.network_allow, toggle + connectionRows(ctx, accessOnly, e => e.from === info.key ? e.to : e.from), accessOnly.length);
  }
  if (!editing && !ctx.editingTarget && info.notes?.length) html += section(tr.notes, info.notes.map(n => `<div class="note">${esc(n)}</div>`).join(''));
  html += addresses(info);
  html += section(tr.keyFacts, facts(info));
  html += access(ctx, info);
  const rest = info.details.filter(d => !PLACED.has(d.label));
  html += rest.length ? allDetails({ ...info, details: rest }) : '';
  html += footer(info);
  return html;
}
