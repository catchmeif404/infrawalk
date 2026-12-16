// infrawalk viewer: draws the scene the server built, read-only.
// Walk into boxes (account ⊃ VPC ⊃ subnet tier ⊃ cluster ⊃ service), select a
// resource to see its panel and light up its connections, switch to a target.
import * as THREE from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { CSS2DObject, CSS2DRenderer } from 'three/addons/renderers/CSS2DRenderer.js';
import './style.css';
import { t, toggleLang } from './i18n';
import { layout, type Layout, type Rect } from './layout';
import type { Box, Document, Edge, Info, Node, Rule, Scene } from './types';

// ── constants ───────────────────────────────────────────────────────────────
const API_SCENE = './api/scene';
const API_EVENTS = './api/events';
const CURRENT = 'current';
const FLY_MS = 450;
const DIM = 0.14;
const LABEL_ZOOM = 1.6;

const BOX_STYLE: Record<string, { fill: string; edge: string; wall: number }> = {
  account: { fill: '#111a24', edge: '#2f6beb', wall: 0 },
  project: { fill: '#10241f', edge: '#3ecf8e', wall: 0 },
  vpc: { fill: '#13263a', edge: '#4f8cff', wall: 2.4 },
  public: { fill: '#10291f', edge: '#34d399', wall: 0 },
  private: { fill: '#1d1a33', edge: '#a78bfa', wall: 0 },
  cluster: { fill: '#2a2112', edge: '#fbbf24', wall: 0 },
  global: { fill: '#1a1f27', edge: '#94a3b8', wall: 0 },
  outside: { fill: '#1d1f22', edge: '#9ca3af', wall: 0 },
};
const NODE_COLOR: Record<string, string> = {
  service: '#4f8cff', database: '#34d399', cache: '#f472b6', load_balancer: '#fbbf24', subnet: '#64748b',
  nat: '#22d3ee', bucket: '#fb923c', dns_record: '#a78bfa', role: '#e879f9', external: '#94a3b8',
  function: '#f97316', kv: '#14b8a6', queue: '#eab308',
};
const EDGE_COLOR: Record<string, string> = {
  http: '#60a5fa', sql: '#34d399', cache: '#f472b6', s3: '#fb923c', dns: '#a78bfa', deploy: '#e879f9',
  network_allow: '#f87171', queue: '#facc15', storage: '#fb923c', kv: '#14b8a6', other: '#cbd5e1',
};
const CHANGE_COLOR = { added: '#fbbf24', removed: '#f87171', moved: '#38bdf8' };

// ── state ───────────────────────────────────────────────────────────────────
interface State {
  doc: Document | null;
  sceneName: string;
  focus: string; // box id, '' = whole map
  selected: string; // node or box key
  query: string;
}
const st: State = { doc: null, sceneName: CURRENT, focus: '', selected: '', query: '' };

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const esc = (s: unknown) => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);

function scene(): Scene {
  const doc = st.doc!;
  return doc.targets.find(s => s.name === st.sceneName) ?? doc.current;
}

// ── three setup ─────────────────────────────────────────────────────────────
const stage = $('stage');
const renderer = new THREE.WebGLRenderer({ antialias: true });
renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
renderer.setClearColor('#0b1016');
stage.prepend(renderer.domElement);
const labelRenderer = new CSS2DRenderer({ element: $('labels') });
const world3 = new THREE.Scene();
const camera = new THREE.OrthographicCamera(-10, 10, 10, -10, -1000, 1000);
const controls = new OrbitControls(camera, renderer.domElement);
controls.enableDamping = true;
controls.maxPolarAngle = Math.PI * 0.47;
controls.minZoom = 0.2;
controls.maxZoom = 12;
world3.add(new THREE.HemisphereLight(0xffffff, 0x334455, 1.8));
const sun = new THREE.DirectionalLight(0xffffff, 1.3);
sun.position.set(30, 60, 20);
world3.add(sun);
const world = new THREE.Group();
world3.add(world);
const ISO = new THREE.Vector3(1, 0.9, 1).normalize();

// ── objects ─────────────────────────────────────────────────────────────────
interface NodeObj { node: Node; group: THREE.Group; mats: THREE.Material[]; label: HTMLDivElement; picker: THREE.Mesh }
interface BoxObj { box: Box; rect: Rect; mats: THREE.Material[]; label: HTMLDivElement; slab: THREE.Mesh }
interface EdgeObj { edge: Edge; mats: THREE.Material[] }

let lay: Layout = { rects: new Map(), points: new Map(), depth: new Map() };
let nodeObjs = new Map<string, NodeObj>();
let boxObjs = new Map<string, BoxObj>();
let edgeObjs: EdgeObj[] = [];
let pickables: THREE.Object3D[] = [];

function clearWorld() {
  world.traverse(o => {
    const m = o as THREE.Mesh;
    m.geometry?.dispose();
    const mat = m.material;
    if (mat) (Array.isArray(mat) ? mat : [mat]).forEach(x => x.dispose());
  });
  world.clear();
  $('labels').querySelectorAll('.bl,.nl').forEach(el => el.remove());
  nodeObjs = new Map(); boxObjs = new Map(); edgeObjs = []; pickables = [];
}

function addLabel(cls: string, html: string, pos: THREE.Vector3, onClick: () => void): HTMLDivElement {
  const div = document.createElement('div');
  div.className = cls;
  div.innerHTML = html;
  div.addEventListener('pointerdown', e => e.stopPropagation());
  div.addEventListener('click', e => { e.stopPropagation(); onClick(); });
  const o = new CSS2DObject(div);
  o.position.copy(pos);
  world.add(o);
  return div;
}

function mat(color: string, opacity = 1): THREE.MeshStandardMaterial {
  const m = new THREE.MeshStandardMaterial({ color, roughness: 0.55, metalness: 0.1, transparent: true, opacity });
  m.userData.base = opacity;
  return m;
}

function shape(kind: string): THREE.BufferGeometry {
  switch (kind) {
    case 'database': return new THREE.CylinderGeometry(0.75, 0.75, 1.1, 28);
    case 'cache': return new THREE.CylinderGeometry(0.75, 0.75, 0.55, 28);
    case 'load_balancer': return new THREE.CylinderGeometry(0.9, 0.9, 0.35, 6);
    case 'subnet': return new THREE.BoxGeometry(1.6, 0.14, 1.6);
    case 'nat': return new THREE.OctahedronGeometry(0.7);
    case 'bucket': return new THREE.CylinderGeometry(0.8, 0.55, 1.0, 24);
    case 'dns_record': return new THREE.SphereGeometry(0.55, 24, 16);
    case 'role': return new THREE.TorusGeometry(0.5, 0.16, 12, 28);
    case 'external': return new THREE.IcosahedronGeometry(0.75);
    case 'function': return new THREE.ConeGeometry(0.7, 1.2, 5);
    case 'kv': return new THREE.BoxGeometry(1.1, 0.5, 1.1);
    case 'queue': return new THREE.CapsuleGeometry(0.35, 0.9, 6, 12).rotateZ(Math.PI / 2);
  }
  return new THREE.BoxGeometry(1.4, 1.0, 1.4);
}

function systemColor(name?: string): string | undefined {
  return st.doc?.systems?.find(s => s.name === name)?.color;
}

function build() {
  clearWorld();
  const sc = scene();
  lay = layout(sc);

  for (const b of sc.boxes) {
    const r = lay.rects.get(b.id);
    if (!r) continue;
    const style = BOX_STYLE[b.kind] ?? BOX_STYLE.outside;
    const w = r.x1 - r.x0, d = r.z1 - r.z0, h = r.floor - r.y;
    const edgeColor = b.change === 'added' ? CHANGE_COLOR.added : b.change === 'removed' ? CHANGE_COLOR.removed : style.edge;
    const slabMat = mat(b.change === 'removed' ? '#2a1216' : style.fill, 0.82);
    slabMat.depthWrite = false;
    const slab = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), slabMat);
    slab.position.set((r.x0 + r.x1) / 2, r.y + h / 2, (r.z0 + r.z1) / 2);
    slab.userData.box = b.id;
    slab.renderOrder = -1;
    world.add(slab);
    pickables.push(slab);
    const lineMat = new THREE.LineBasicMaterial({ color: edgeColor, transparent: true, opacity: 0.9 });
    lineMat.userData.base = 0.9;
    const outline = new THREE.LineSegments(new THREE.EdgesGeometry(slab.geometry), lineMat);
    outline.position.copy(slab.position);
    world.add(outline);
    const mats: THREE.Material[] = [slabMat, lineMat];
    if (style.wall) {
      const wallMat = new THREE.LineBasicMaterial({ color: edgeColor, transparent: true, opacity: 0.3 });
      wallMat.userData.base = 0.3;
      const wall = new THREE.LineSegments(new THREE.EdgesGeometry(new THREE.BoxGeometry(w, style.wall, d)), wallMat);
      wall.position.set(slab.position.x, r.floor + style.wall / 2, slab.position.z);
      world.add(wall);
      mats.push(wallMat);
    }
    const change = b.change ? ` ${b.change}` : '';
    const label = addLabel(`bl${change}`, boxLabel(b),
      new THREE.Vector3(r.x0 + 0.3, r.floor + 0.05, r.z0 + 0.65), () => goTo(b.id, b.info ? b.id : ''));
    boxObjs.set(b.id, { box: b, rect: r, mats, label, slab });
  }

  for (const n of sc.nodes) {
    const p = lay.points.get(n.key);
    if (!p || n.hidden) continue;
    const group = new THREE.Group();
    group.position.set(p.x, p.y, p.z);
    const color = n.change === 'removed' ? CHANGE_COLOR.removed : NODE_COLOR[n.kind] ?? '#9ca3af';
    const geo = shape(n.kind);
    geo.computeBoundingBox();
    const body = new THREE.Mesh(geo, mat(color, n.change === 'removed' ? 0.45 : 1));
    body.position.y = -(geo.boundingBox!.min.y) + 0.02;
    if (n.kind === 'role') body.rotation.x = Math.PI / 2;
    group.add(body);
    const mats: THREE.Material[] = [body.material as THREE.Material];
    const sys = systemColor(n.system);
    const ringColor = n.change === 'added' ? CHANGE_COLOR.added : n.change === 'moved' ? CHANGE_COLOR.moved : sys;
    if (ringColor) {
      const ringMat = new THREE.MeshBasicMaterial({ color: ringColor, side: THREE.DoubleSide, transparent: true, opacity: 0.9 });
      ringMat.userData.base = 0.9;
      const ring = new THREE.Mesh(new THREE.RingGeometry(1.0, 1.18, 40), ringMat);
      ring.rotation.x = -Math.PI / 2;
      ring.position.y = 0.02;
      group.add(ring);
      mats.push(ringMat);
    }
    const picker = new THREE.Mesh(new THREE.BoxGeometry(1.9, 1.8, 1.9), new THREE.MeshBasicMaterial({ visible: false }));
    picker.position.y = 0.9;
    picker.userData.node = n.key;
    group.add(picker);
    pickables.push(picker);
    world.add(group);
    const label = addLabel(`nl ${n.change ?? ''}`, esc(n.title), new THREE.Vector3(p.x, p.y, p.z), () => select(n.key));
    nodeObjs.set(n.key, { node: n, group, mats, label, picker });
  }

  for (const e of sc.edges) {
    const a = anchor(e.from), b = anchor(e.to);
    if (!a || !b) continue;
    const arch = 1.5 + a.distanceTo(b) * 0.08;
    const curve = new THREE.CubicBezierCurve3(a, a.clone().add(new THREE.Vector3(0, arch, 0)), b.clone().add(new THREE.Vector3(0, arch, 0)), b);
    const color = e.change === 'added' ? CHANGE_COLOR.added : e.change === 'removed' ? CHANGE_COLOR.removed : EDGE_COLOR[e.kind] ?? EDGE_COLOR.other;
    const dashed = e.kind === 'network_allow' || e.change === 'removed' || e.change === 'added';
    const lineMat = new THREE.LineDashedMaterial({ color, dashSize: dashed ? 0.4 : 1000, gapSize: dashed ? 0.25 : 0, transparent: true, opacity: 0.55 });
    lineMat.userData.base = 0.55;
    const line = new THREE.Line(new THREE.BufferGeometry().setFromPoints(curve.getPoints(48)), lineMat);
    line.computeLineDistances();
    const coneMat = new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.7 });
    coneMat.userData.base = 0.7;
    const cone = new THREE.Mesh(new THREE.ConeGeometry(0.14, 0.42, 10), coneMat);
    cone.position.copy(curve.getPoint(0.985));
    cone.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), curve.getTangent(0.985).normalize());
    world.add(line, cone);
    edgeObjs.push({ edge: e, mats: [lineMat, coneMat] });
  }
  applyFocus();
}

// Boxes that are resources show their kind and name; boxes infrawalk makes up
// (subnet tiers, account-wide, outside) show only their translated kind.
function boxKindLabel(b: Box): string {
  const tr = t();
  if (b.kind === 'account' && b.provider) return tr.provider[b.provider] ?? `${b.provider} · ${tr.boxKind.account}`;
  return tr.boxKind[b.kind] ?? b.kind;
}

function boxLabel(b: Box): string {
  const kind = esc(boxKindLabel(b));
  return b.info ? `<small>${kind}</small>${esc(b.title)}` : kind;
}

function boxTitle(b: Box | undefined): string {
  if (!b) return '';
  return b.info ? b.title : boxKindLabel(b);
}

function anchor(key: string): THREE.Vector3 | null {
  const p = lay.points.get(key);
  if (p && nodeObjs.has(key)) return new THREE.Vector3(p.x, p.y + 1.1, p.z);
  const r = lay.rects.get(key);
  if (r) return new THREE.Vector3((r.x0 + r.x1) / 2, r.floor + 0.3, (r.z0 + r.z1) / 2);
  return null;
}

// ── tree helpers ────────────────────────────────────────────────────────────
function boxById(id: string): Box | undefined { return scene().boxes.find(b => b.id === id); }
function nodeByKey(key: string): Node | undefined { return scene().nodes.find(n => n.key === key); }

function ancestors(boxId: string): string[] {
  const out: string[] = [];
  for (let id = boxId, i = 0; id && i < 16; i++) {
    out.unshift(id);
    id = boxById(id)?.parent ?? '';
  }
  return out;
}

function inside(boxId: string, focus: string): boolean {
  return !focus || ancestors(boxId).includes(focus);
}

function infoOf(key: string): Info | undefined {
  return nodeByKey(key) ?? boxById(key)?.info;
}

function titleOf(key: string): string {
  return infoOf(key)?.title ?? (boxTitle(boxById(key)) || key);
}

// ── focus, selection, search ────────────────────────────────────────────────
function matches(info: Info, q: string): boolean {
  if (!q) return true;
  const hay = [info.title, info.key, info.awsId, ...info.details.map(d => d.value), info.credentials?.taskRole,
    info.credentials?.executionRole, ...(info.credentials?.secrets ?? [])].join(' ').toLowerCase();
  return hay.includes(q.toLowerCase());
}

function setOpacity(mats: THREE.Material[], factor: number) {
  for (const m of mats) m.opacity = (m.userData.base as number) * factor;
}

function applyFocus() {
  const sc = scene();
  // Only a selected resource (not a selected box) lights up its connections.
  const sel = nodeObjs.has(st.selected) ? st.selected : '';
  const neighbors = new Set<string>();
  if (sel) {
    neighbors.add(sel);
    for (const e of sc.edges) {
      if (e.from === sel) neighbors.add(e.to);
      if (e.to === sel) neighbors.add(e.from);
    }
  }
  const zoomed = camera.zoom >= LABEL_ZOOM;
  for (const [key, o] of nodeObjs) {
    const inFocus = inside(o.node.box, st.focus);
    const lit = (sel ? neighbors.has(key) : inFocus) && matches(o.node, st.query);
    setOpacity(o.mats, lit ? 1 : DIM);
    const showLabel = sel ? neighbors.has(key) : (inFocus && (st.focus !== '' || zoomed)) || (st.query !== '' && lit);
    o.label.classList.toggle('hide', !showLabel);
    o.label.classList.toggle('sel', key === sel);
  }
  const focusDepth = st.focus ? (lay.depth.get(st.focus) ?? 0) : 0;
  for (const [id, o] of boxObjs) {
    const within = inside(id, st.focus) || ancestors(st.focus).includes(id);
    const lit = !sel && within;
    setOpacity(o.mats, lit || neighbors.has(id) ? 1 : 0.35);
    const depth = lay.depth.get(id) ?? 0;
    o.label.classList.toggle('hide', !(within && depth <= focusDepth + 2));
    o.label.classList.toggle('dim', !within);
  }
  for (const o of edgeObjs) {
    const touches = sel ? o.edge.from === sel || o.edge.to === sel : true;
    const inView = !st.focus || [o.edge.from, o.edge.to].some(k => {
      const n = nodeObjs.get(k)?.node;
      return n ? inside(n.box, st.focus) : inside(k, st.focus);
    });
    setOpacity(o.mats, sel ? (touches ? 1.6 : 0.12) : inView ? 1 : 0.15);
  }
}

function select(key: string) {
  st.selected = key;
  const n = nodeByKey(key);
  if (n && !inside(n.box, st.focus)) st.focus = n.box;
  syncHash();
  applyFocus();
  renderPanel();
  renderCrumbs();
}

function goTo(boxId: string, selectKey = '') {
  st.focus = boxId;
  st.selected = selectKey;
  syncHash();
  fly(boxId);
  applyFocus();
  renderPanel();
  renderCrumbs();
}

function up() {
  if (st.selected) { st.selected = ''; applyFocus(); renderPanel(); syncHash(); return; }
  const parent = boxById(st.focus)?.parent ?? '';
  goTo(parent);
}

// ── camera ──────────────────────────────────────────────────────────────────
function frame(r: Rect | null): { center: THREE.Vector3; span: number } {
  let x0 = Infinity, z0 = Infinity, x1 = -Infinity, z1 = -Infinity, y1 = 1;
  const rects = r ? [r] : [...lay.rects.values()];
  for (const q of rects) { x0 = Math.min(x0, q.x0); z0 = Math.min(z0, q.z0); x1 = Math.max(x1, q.x1); z1 = Math.max(z1, q.z1); y1 = Math.max(y1, q.floor + 3); }
  if (!isFinite(x0)) { x0 = -10; z0 = -10; x1 = 10; z1 = 10; }
  const center = new THREE.Vector3((x0 + x1) / 2, (r?.floor ?? 0), (z0 + z1) / 2);
  const view = new THREE.Matrix4().lookAt(ISO, new THREE.Vector3(), new THREE.Vector3(0, 1, 0)).invert();
  let mx = 0, my = 0;
  for (const x of [x0, x1]) for (const y of [center.y - 0.5, y1]) for (const z of [z0, z1]) {
    const v = new THREE.Vector3(x - center.x, y - center.y, z - center.z).applyMatrix4(view);
    mx = Math.max(mx, Math.abs(v.x)); my = Math.max(my, Math.abs(v.y));
  }
  const rect = stage.getBoundingClientRect();
  const aspect = rect.width / Math.max(1, rect.height);
  return { center, span: Math.max(my, mx / aspect) * 1.08 };
}

let baseSpan = 20;
function fly(boxId: string, instant = false) {
  const whole = frame(null);
  baseSpan = whole.span;
  resize();
  const target = boxId && lay.rects.has(boxId) ? frame(lay.rects.get(boxId)!) : whole;
  const fromTarget = controls.target.clone(), fromZoom = camera.zoom;
  const toZoom = baseSpan / Math.max(target.span, 0.1);
  const dir = camera.position.clone().sub(controls.target).normalize();
  const useDir = instant || dir.lengthSq() < 0.5 ? ISO.clone() : dir;
  const start = performance.now();
  const step = (now: number) => {
    const k = instant ? 1 : Math.min(1, (now - start) / FLY_MS);
    const e = 1 - Math.pow(1 - k, 3);
    controls.target.lerpVectors(fromTarget, target.center, e);
    camera.zoom = fromZoom + (toZoom - fromZoom) * e;
    camera.position.copy(controls.target).addScaledVector(useDir, 200);
    camera.updateProjectionMatrix();
    if (k < 1) requestAnimationFrame(step); else applyFocus();
  };
  requestAnimationFrame(step);
}

function resize() {
  const r = stage.getBoundingClientRect();
  renderer.setSize(r.width, r.height);
  labelRenderer.setSize(r.width, r.height);
  const aspect = r.width / Math.max(1, r.height);
  camera.left = -baseSpan * aspect; camera.right = baseSpan * aspect; camera.top = baseSpan; camera.bottom = -baseSpan;
  camera.updateProjectionMatrix();
}
new ResizeObserver(resize).observe(stage);

let lastZoomed = false;
controls.addEventListener('change', () => {
  const zoomed = camera.zoom >= LABEL_ZOOM;
  if (zoomed !== lastZoomed) { lastZoomed = zoomed; applyFocus(); }
});

renderer.setAnimationLoop(() => {
  controls.update();
  renderer.render(world3, camera);
  labelRenderer.render(world3, camera);
});

// ── picking ─────────────────────────────────────────────────────────────────
const ray = new THREE.Raycaster();
const pointer = new THREE.Vector2();
let downAt: { x: number; y: number } | null = null;

function pick(ev: PointerEvent): { node?: string; box?: string } {
  const r = renderer.domElement.getBoundingClientRect();
  pointer.set(((ev.clientX - r.left) / r.width) * 2 - 1, -((ev.clientY - r.top) / r.height) * 2 + 1);
  ray.setFromCamera(pointer, camera);
  let deepest: { box: string; depth: number } | null = null;
  for (const hit of ray.intersectObjects(pickables, false)) {
    const node = hit.object.userData.node as string | undefined;
    if (node) return { node };
    const box = hit.object.userData.box as string | undefined;
    if (box && inside(box, st.focus)) {
      const depth = lay.depth.get(box) ?? 0;
      if (!deepest || depth > deepest.depth) deepest = { box, depth };
    }
  }
  return deepest ? { box: deepest.box } : {};
}

renderer.domElement.addEventListener('pointerdown', ev => { downAt = { x: ev.clientX, y: ev.clientY }; });
renderer.domElement.addEventListener('pointermove', ev => {
  if (!st.doc) return;
  const hit = pick(ev);
  renderer.domElement.style.cursor = hit.node || hit.box ? 'pointer' : '';
});
renderer.domElement.addEventListener('pointerup', ev => {
  if (!st.doc || !downAt || Math.hypot(ev.clientX - downAt.x, ev.clientY - downAt.y) > 5) return;
  const hit = pick(ev);
  if (hit.node) select(hit.node);
  else if (hit.box && hit.box !== st.focus) {
    // Walk one level at a time: enter the child of the focus on the way to the hit box.
    const path = ancestors(hit.box);
    const next = path[path.indexOf(st.focus) + 1] ?? path[0];
    goTo(next);
  }
});

// ── panel ───────────────────────────────────────────────────────────────────
const link = (key: string, text?: string) => `<button class="link" data-go="${esc(key)}">${esc(text ?? titleOf(key))}</button>`;

function rules(list: Rule[] | null | undefined): string {
  const tr = t();
  if (!list?.length) return `<p>${tr.noInbound}</p>`;
  return `<ul>${list.map(r => {
    const src = r.fromKey ? link(r.fromKey, r.from) : esc(r.from ?? r.cidr ?? '');
    const desc = r.description ? ` <small>— ${esc(r.description)}</small>` : '';
    return `<li><code>${esc(r.protocol)} ${esc(r.ports)}</code> ← ${src}${desc}</li>`;
  }).join('')}</ul>`;
}

function renderPanel() {
  const panel = $('panel');
  const tr = t();
  const key = st.selected || st.focus;
  const info = key ? infoOf(key) : undefined;
  if (!info) {
    const box = boxById(st.focus);
    panel.innerHTML = `<h2>${esc(boxTitle(box) || st.doc?.title || 'infrawalk')}</h2><p>${tr.pickHint}</p><p>${tr.readOnly}</p>${legend()}`;
    return;
  }
  const badges = [tr.kind[info.kind] ?? info.kind, tr.origin[info.origin]].map(b => `<span class="badge">${esc(b)}</span>`);
  if (info.change) badges.push(`<span class="badge ${info.change}">${esc(tr.change[info.change])}</span>`);
  const sys = st.doc?.systems?.find(s => s.name === info.system);
  let html = `<h2>${esc(info.title)}</h2><div class="badges">${badges.join('')}</div>`;
  if (info.awsId) html += `<div class="awsid"><code>${esc(info.awsId)}</code><button data-copy="${esc(info.awsId)}">${tr.copy}</button></div>`;
  if (sys) html += `<p><span class="swatch" style="background:${esc(sys.color)}"></span>${tr.system}: ${esc(sys.title || sys.name)}</p>`;
  if (info.notes?.length) html += `<h3>${tr.notes}</h3>${info.notes.map(n => `<div class="note">${esc(n)}</div>`).join('')}`;
  if (info.details.length) {
    html += `<h3>${tr.details}</h3><table>${info.details.map(d => `<tr><td>${esc(d.label)}</td><td>${esc(d.value)}</td></tr>`).join('')}</table>`;
  }
  const c = info.credentials;
  if (c) {
    html += `<h3>${tr.credentials}</h3><table>`;
    if (c.taskRole) html += `<tr><td>${tr.taskRole}</td><td><code>${esc(c.taskRole)}</code></td></tr>`;
    if (c.executionRole) html += `<tr><td>${tr.executionRole}</td><td><code>${esc(c.executionRole)}</code></td></tr>`;
    if (c.secrets?.length) html += `<tr><td>${tr.secrets}</td><td>${c.secrets.map(s => `<code>${esc(s)}</code>`).join('<br>')}</td></tr>`;
    html += `</table>`;
  }
  if (info.securityGroups?.length) {
    html += `<h3>${tr.securityGroups}</h3>` + info.securityGroups.map(g => `<div class="sg">${link(g.key, g.title)}${rules(g.inbound)}</div>`).join('');
  }
  if (info.kind === 'security_group') html += `<h3>${tr.inbound}</h3><div class="sg">${rules(info.inbound)}</div>`;
  const edges = scene().edges;
  const conn = (list: Edge[], other: (e: Edge) => string) => list.length
    ? `<ul class="conns">${list.map(e => `<li>${link(other(e))} <code>${esc(e.kind)}</code>${e.change ? ` <span class="badge ${e.change}">${esc(tr.change[e.change])}</span>` : ''}` +
      `${e.via || e.evidence || e.note ? `<small>${esc([e.via && `${tr.via}: ${e.via}`, e.evidence, e.note].filter(Boolean).join(' · '))}</small>` : ''}</li>`).join('')}</ul>`
    : `<p>${tr.none}</p>`;
  html += `<h3>${tr.outgoing}</h3>${conn(edges.filter(e => e.from === info.key), e => e.to)}`;
  html += `<h3>${tr.incoming}</h3>${conn(edges.filter(e => e.to === info.key), e => e.from)}`;
  panel.innerHTML = html;
}

function legend(): string {
  const systems = st.doc?.systems ?? [];
  if (!systems.length) return '';
  return `<h3>${t().system}</h3>` + systems.map(s => `<p><span class="swatch" style="background:${esc(s.color)}"></span>${esc(s.title || s.name)}</p>`).join('');
}

$('panel').addEventListener('click', ev => {
  const el = ev.target as HTMLElement;
  const go = el.closest<HTMLElement>('[data-go]')?.dataset.go;
  if (go) {
    if (nodeByKey(go)) select(go);
    else if (boxById(go)) goTo(go, go);
    else { st.selected = go; renderPanel(); }
  }
  const copy = el.dataset.copy;
  if (copy) {
    void navigator.clipboard.writeText(copy).then(() => { el.textContent = t().copied; });
  }
});

// ── header: crumbs, scenes, search, language ────────────────────────────────
function renderCrumbs() {
  const tr = t();
  const parts = [`<button data-box="">${tr.home}</button>`];
  for (const id of ancestors(st.focus)) parts.push(`<span>›</span><button data-box="${esc(id)}">${esc(boxTitle(boxById(id)) || id)}</button>`);
  $('crumbs').innerHTML = parts.join('');
}
$('crumbs').addEventListener('click', ev => {
  const b = (ev.target as HTMLElement).closest<HTMLElement>('[data-box]');
  if (b) goTo(b.dataset.box ?? '');
});

function renderScenes() {
  const doc = st.doc!;
  const tr = t();
  const list = [{ name: CURRENT, title: tr.current }, ...doc.targets.map(s => ({ name: s.name, title: `${tr.target}: ${s.title || s.name}` }))];
  $('scenes').innerHTML = list.map(s => `<button data-scene="${esc(s.name)}" aria-pressed="${s.name === st.sceneName}">${esc(s.title)}</button>`).join('');
}
$('scenes').addEventListener('click', ev => {
  const b = (ev.target as HTMLElement).closest<HTMLElement>('[data-scene]');
  if (b) setScene(b.dataset.scene ?? CURRENT);
});

function setScene(name: string) {
  st.sceneName = name;
  if (st.focus && !boxById(st.focus)) st.focus = '';
  if (st.selected && !infoOf(st.selected)) st.selected = '';
  renderScenes();
  build();
  fly(st.focus, true);
  renderPanel();
  renderCrumbs();
  syncHash();
}

const search = $<HTMLInputElement>('search');
const results = $<HTMLUListElement>('results');
search.addEventListener('input', () => {
  st.query = search.value.trim();
  applyFocus();
  if (!st.query) { results.hidden = true; return; }
  const sc = scene();
  const infos: Info[] = [...sc.nodes, ...sc.boxes.flatMap(b => (b.info ? [b.info] : []))];
  const hits = infos.filter(i => matches(i, st.query)).slice(0, 12);
  results.innerHTML = hits.map(h => `<li data-go="${esc(h.key)}">${esc(h.title)}<small>${esc(t().kind[h.kind] ?? h.kind)}</small></li>`).join('');
  results.hidden = hits.length === 0;
});
results.addEventListener('click', ev => {
  const key = (ev.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
  if (!key) return;
  results.hidden = true;
  if (nodeByKey(key)) select(key); else goTo(key, key);
});
search.addEventListener('keydown', ev => {
  if (ev.key === 'Escape') { search.value = ''; st.query = ''; results.hidden = true; applyFocus(); search.blur(); }
  if (ev.key === 'Enter') (results.querySelector('li') as HTMLElement | null)?.click();
});

$('lang').addEventListener('click', () => { toggleLang(); renderChrome(); build(); renderPanel(); });

function renderChrome() {
  const tr = t();
  $('lang').textContent = tr.language;
  search.placeholder = tr.search;
  search.title = tr.searchHint;
  $('hint').textContent = tr.keys;
  renderCrumbs();
  if (st.doc) { renderScenes(); renderErrors(); }
}

function renderErrors() {
  const doc = st.doc!;
  const el = $('errors');
  const tr = t();
  const parts: string[] = [];
  if (doc.errors.length) parts.push(`${tr.errors}${doc.errors.map(e => `<code>${esc(e)}</code>`).join('')}`);
  else if (doc.warnings) parts.push(esc(tr.warnings(doc.warnings)));
  el.innerHTML = parts.join('');
  el.hidden = parts.length === 0;
  el.style.background = doc.errors.length ? '' : '#2a2410';
}

document.addEventListener('keydown', ev => {
  if (ev.target === search) return;
  if (ev.key === '/') { ev.preventDefault(); search.focus(); }
  else if (ev.key === 'Escape' || ev.key === 'Backspace') { ev.preventDefault(); up(); }
  else if (ev.key === 't' || ev.key === 'T') {
    const names = [CURRENT, ...(st.doc?.targets.map(s => s.name) ?? [])];
    setScene(names[(names.indexOf(st.sceneName) + 1) % names.length]);
  }
});

// ── address: #scene=…&box=…&sel=… ───────────────────────────────────────────
function syncHash() {
  const p = new URLSearchParams();
  if (st.sceneName !== CURRENT) p.set('scene', st.sceneName);
  if (st.focus) p.set('box', st.focus);
  if (st.selected) p.set('sel', st.selected);
  const next = p.toString();
  if (location.hash.slice(1) !== next) history.replaceState(null, '', next ? `#${next}` : location.pathname);
}

function readHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  st.sceneName = p.get('scene') ?? CURRENT;
  st.focus = p.get('box') ?? '';
  st.selected = p.get('sel') ?? '';
}

// A pasted link or the back button changes only the hash.
window.addEventListener('hashchange', () => {
  if (!st.doc) return;
  const before = st.sceneName;
  readHash();
  if (st.sceneName !== before) { setScene(st.sceneName); return; }
  if (st.focus && !boxById(st.focus)) st.focus = '';
  fly(st.focus);
  applyFocus();
  renderPanel();
  renderCrumbs();
});

// ── loading ─────────────────────────────────────────────────────────────────
async function load(first: boolean) {
  const res = await fetch(API_SCENE, { cache: 'no-store' });
  st.doc = (await res.json()) as Document;
  document.title = `${st.doc.title} · infrawalk`;
  $('title').textContent = st.doc.title;
  if (first) readHash();
  if (!st.doc.targets.some(s => s.name === st.sceneName)) st.sceneName = CURRENT;
  if (st.focus && !boxById(st.focus)) st.focus = '';
  if (st.selected && !infoOf(st.selected)) st.selected = '';
  renderChrome();
  build();
  if (first) fly(st.focus, true);
  renderPanel();
}

renderChrome();
void load(true);
const events = new EventSource(API_EVENTS);
events.addEventListener('change', () => { void load(false); });
