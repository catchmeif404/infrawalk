// infrawalk viewer: draws the scene the server built, read-only.
// Walk into boxes (account ⊃ VPC ⊃ subnet tier ⊃ cluster ⊃ service), select a
// resource to see its panel and light up its connections, switch to a target.
import * as THREE from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { CSS2DObject, CSS2DRenderer } from 'three/addons/renderers/CSS2DRenderer.js';
import './style.css';
import { t, toggleLang } from './i18n';
import { Line2 } from 'three/addons/lines/Line2.js';
import { LineGeometry } from 'three/addons/lines/LineGeometry.js';
import { LineMaterial } from 'three/addons/lines/LineMaterial.js';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { makeIcon, shared, statusLight } from './icons';
import { layout, type Layout, type Rect } from './layout';
import { DARK, initialTheme, LIGHT, saveTheme, type Theme } from './theme';
import type { Box, Document, Edge, Info, Node, Rule, Scene } from './types';

// ── constants ───────────────────────────────────────────────────────────────
const API_SCENE = './api/scene';
const API_EVENTS = './api/events';
const CURRENT = 'current';
const FLY_MS = 450;
const DIM = 0.14;
// What is not connected to the selected resource nearly disappears.
const SEL_DIM = 0.06;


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
let theme: Theme = initialTheme();
saveTheme(theme);
const stage = $('stage');
const renderer = new THREE.WebGLRenderer({ antialias: true });
renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
renderer.shadowMap.enabled = true;
renderer.shadowMap.type = THREE.PCFSoftShadowMap;
// The map does not move: shadows are drawn once per build, not every frame.
renderer.shadowMap.autoUpdate = false;
renderer.outputColorSpace = THREE.SRGBColorSpace;
stage.prepend(renderer.domElement);
const labelRenderer = new CSS2DRenderer({ element: $('labels') });
const world3 = new THREE.Scene();
const camera = new THREE.OrthographicCamera(-10, 10, 10, -10, -1000, 1000);
const controls = new OrbitControls(camera, renderer.domElement);
controls.enableDamping = true;
controls.maxPolarAngle = Math.PI * 0.47;
controls.minZoom = 0.2;
controls.maxZoom = 12;
const hemi = new THREE.HemisphereLight(0xffffff, 0xc7ccd6, 1.5);
world3.add(hemi);
const sun = new THREE.DirectionalLight(0xffffff, 2.2);
sun.castShadow = true;
sun.shadow.mapSize.set(2048, 2048);
sun.shadow.bias = -0.0004;
sun.shadow.normalBias = 0.02;
sun.shadow.radius = 4;
world3.add(sun, sun.target);
const world = new THREE.Group();
world3.add(world);
const ISO = new THREE.Vector3(1, 0.9, 1).normalize();

function applyTheme() {
  renderer.setClearColor(theme.background);
  hemi.color.set(theme.hemiSky);
  hemi.groundColor.set(theme.hemiGround);
  sun.intensity = theme.sun;
  document.documentElement.dataset.theme = theme.name;
}
applyTheme();

// ── objects ─────────────────────────────────────────────────────────────────
interface NodeObj { node: Node; group: THREE.Group; mats: THREE.Material[]; label: HTMLDivElement; picker: THREE.Mesh }
interface BoxObj { box: Box; rect: Rect; mats: THREE.Material[]; label: HTMLDivElement; slab: THREE.Mesh }
interface EdgeObj { edge: Edge; mats: THREE.Material[]; objs: THREE.Object3D[]; mid: THREE.Vector3 }

// One arrow head shape for every connection.
const CONE = shared(new THREE.ConeGeometry(0.13, 0.38, 12));
// The ring under a selected resource.
const SEL_RING = shared(new THREE.RingGeometry(1.25, 1.45, 48));

let lay: Layout = { rects: new Map(), points: new Map(), depth: new Map() };
let nodeObjs = new Map<string, NodeObj>();
let boxObjs = new Map<string, BoxObj>();
let edgeObjs: EdgeObj[] = [];
let pickables: THREE.Object3D[] = [];
let lineMats: LineMaterial[] = [];

function clearWorld() {
  world.traverse(o => {
    const m = o as THREE.Mesh;
    if (!m.geometry?.userData.shared) m.geometry?.dispose();
    const mat = m.material;
    if (mat) (Array.isArray(mat) ? mat : [mat]).forEach(x => x.dispose());
  });
  world.clear();
  $('labels').querySelectorAll('.bl,.nl').forEach(el => el.remove());
  nodeObjs = new Map(); boxObjs = new Map(); edgeObjs = []; pickables = []; lineMats = []; bundleMats = [];
  bundleGroup.clear();
  selectionGroup.clear();
  hovered = '';
}

function addLabel(cls: string, html: string, pos: THREE.Vector3, onClick: () => void, anchorX = 0.5): HTMLDivElement {
  const div = document.createElement('div');
  div.className = cls;
  div.innerHTML = html;
  div.addEventListener('pointerdown', e => e.stopPropagation());
  div.addEventListener('click', e => { e.stopPropagation(); onClick(); });
  const o = new CSS2DObject(div);
  o.center.set(anchorX, 0.5);
  o.position.copy(pos);
  world.add(o);
  return div;
}

function basic(color: string, opacity: number, extra: THREE.MeshBasicMaterialParameters = {}): THREE.MeshBasicMaterial {
  const m = new THREE.MeshBasicMaterial({ color, transparent: true, opacity, ...extra });
  m.userData.base = opacity;
  return m;
}

function systemColor(name?: string): string | undefined {
  return st.doc?.systems?.find(s => s.name === name)?.color;
}

/** Ground grid under the whole map, sized to the layout. */
function ground() {
  let x0 = -20, z0 = -20, x1 = 20, z1 = 20;
  for (const r of lay.rects.values()) { x0 = Math.min(x0, r.x0); z0 = Math.min(z0, r.z0); x1 = Math.max(x1, r.x1); z1 = Math.max(z1, r.z1); }
  const size = Math.ceil(Math.max(x1 - x0, z1 - z0) / 10) * 10 + 60;
  const grid = new THREE.GridHelper(size, size / 2, theme.gridMajor, theme.grid);
  grid.position.set((x0 + x1) / 2, -0.02, (z0 + z1) / 2);
  world.add(grid);
  const floor = new THREE.Mesh(new THREE.PlaneGeometry(size, size), new THREE.ShadowMaterial({ opacity: theme.name === 'light' ? 0.12 : 0.3 }));
  floor.rotation.x = -Math.PI / 2;
  floor.position.copy(grid.position).setY(-0.03);
  floor.receiveShadow = true;
  world.add(floor);
  // Fit the sun's shadow camera to the map.
  const cx = (x0 + x1) / 2, cz = (z0 + z1) / 2, half = Math.max(x1 - x0, z1 - z0) / 2 + 6;
  sun.position.set(cx + 25, 60, cz + 35);
  sun.target.position.set(cx, 0, cz);
  const sc = sun.shadow.camera;
  sc.left = -half * 1.4; sc.right = half * 1.4; sc.top = half * 1.4; sc.bottom = -half * 1.4; sc.near = 1; sc.far = 200;
  sc.updateProjectionMatrix();
}

/** Counts of resources under each box, and how many failed. */
function boxStats(sc: Scene): Map<string, { total: number; failed: number }> {
  const out = new Map<string, { total: number; failed: number }>();
  const parent = new Map(sc.boxes.map(b => [b.id, b.parent ?? '']));
  for (const n of sc.nodes) {
    if (n.hidden) continue;
    for (let id = n.box, i = 0; id && i < 16; i++) {
      const s = out.get(id) ?? { total: 0, failed: 0 };
      s.total++;
      if (n.health === 'failed') s.failed++;
      out.set(id, s);
      id = parent.get(id) ?? '';
    }
  }
  return out;
}

function build() {
  clearWorld();
  const sc = scene();
  lay = layout(sc);
  ground();
  const stats = boxStats(sc);

  for (const b of sc.boxes) {
    const r = lay.rects.get(b.id);
    if (!r) continue;
    const style = theme.box[b.kind] ?? theme.box.outside;
    const w = r.x1 - r.x0, d = r.z1 - r.z0, h = Math.max(0.12, r.floor - r.y);
    const edgeColor = b.change === 'added' ? theme.change.added : b.change === 'removed' ? theme.change.removed : style.edge;
    const slabMat = new THREE.MeshStandardMaterial({ color: b.change === 'removed' ? '#fde2e2' : style.fill, roughness: 0.95, transparent: true, opacity: style.opacity });
    slabMat.userData.base = style.opacity;
    const slab = new THREE.Mesh(new RoundedBoxGeometry(w, h, d, 2, Math.min(0.18, h / 2)), slabMat);
    slab.position.set((r.x0 + r.x1) / 2, r.y + h / 2, (r.z0 + r.z1) / 2);
    slab.userData.box = b.id;
    slab.receiveShadow = true;
    world.add(slab);
    pickables.push(slab);
    const lineMat = new THREE.LineBasicMaterial({ color: edgeColor, transparent: true, opacity: 0.85 });
    lineMat.userData.base = 0.85;
    const topRect = new THREE.BufferGeometry().setFromPoints([
      new THREE.Vector3(r.x0, 0, r.z0), new THREE.Vector3(r.x1, 0, r.z0), new THREE.Vector3(r.x1, 0, r.z1), new THREE.Vector3(r.x0, 0, r.z1),
    ]);
    const outline = new THREE.LineLoop(topRect, lineMat);
    outline.position.y = r.y + h + 0.005;
    world.add(outline);
    const mats: THREE.Material[] = [slabMat, lineMat];
    if (style.wall) {
      const wallMat = basic(edgeColor, 0.06, { side: THREE.DoubleSide, depthWrite: false });
      const wall = new THREE.Mesh(new THREE.BoxGeometry(w, style.wall, d), wallMat);
      wall.position.set(slab.position.x, r.floor + style.wall / 2, slab.position.z);
      world.add(wall);
      const wallLine = new THREE.LineBasicMaterial({ color: edgeColor, transparent: true, opacity: 0.35 });
      wallLine.userData.base = 0.35;
      const wallEdges = new THREE.LineSegments(new THREE.EdgesGeometry(new THREE.BoxGeometry(w, style.wall, d)), wallLine);
      wallEdges.position.copy(wall.position);
      world.add(wallEdges);
      mats.push(wallMat, wallLine);
    }
    const change = b.change ? ` ${b.change}` : '';
    const label = addLabel(`bl${change}`, boxLabel(b, stats.get(b.id), edgeColor),
      new THREE.Vector3(r.x0 + 0.25, r.floor + 0.02, r.z0 + 0.7), () => goTo(b.id, b.info ? b.id : ''), 0);
    boxObjs.set(b.id, { box: b, rect: r, mats, label, slab });
  }

  for (const n of sc.nodes) {
    const p = lay.points.get(n.key);
    if (!p || n.hidden) continue;
    const color = n.change === 'removed' ? theme.change.removed : theme.node[n.kind] ?? '#94a3b8';
    const icon = makeIcon(n.kind, color, theme);
    const group = icon.group;
    group.position.set(p.x, p.y, p.z);
    const mats = [...icon.materials];
    const ringColor = n.change === 'added' ? theme.change.added : n.change === 'moved' ? theme.change.moved : systemColor(n.system);
    if (ringColor) {
      const ringMat = basic(ringColor, 0.95, { side: THREE.DoubleSide });
      const ring = new THREE.Mesh(new THREE.RingGeometry(1.08, 1.2, 48), ringMat);
      ring.rotation.x = -Math.PI / 2;
      ring.position.y = 0.01;
      group.add(ring);
      mats.push(ringMat);
    }
    if (n.health) {
      const light = statusLight(theme.health[n.health]);
      light.group.position.set(0.55, icon.height + 0.4, 0.55);
      group.add(light.group);
      mats.push(...light.materials);
    }
    const picker = new THREE.Mesh(new THREE.BoxGeometry(1.9, Math.max(1.2, icon.height + 0.3), 1.9), new THREE.MeshBasicMaterial({ visible: false }));
    picker.position.y = Math.max(0.6, (icon.height + 0.3) / 2);
    picker.userData.node = n.key;
    group.add(picker);
    pickables.push(picker);
    world.add(group);
    const dot = n.health ? `<i class="hd ${n.health}"></i>` : '';
    const svc = n.kind === 'resource' ? (n.details.find(d => d.label === 'type')?.value.split(':')[0] ?? '') : '';
    const tag = svc ? `<span class="ty">${esc(svc)}</span>` : '';
    const label = addLabel(`nl ${n.change ?? ''}`, dot + tag + esc(n.title), new THREE.Vector3(p.x, p.y, p.z + 0.95), () => select(n.key));
    nodeObjs.set(n.key, { node: n, group, mats, label, picker });
  }

  const res = new THREE.Vector2();
  renderer.getSize(res);
  for (const e of sc.edges) {
    const a = anchor(e.from), b = anchor(e.to);
    if (!a || !b) continue;
    const arch = 1.4 + a.distanceTo(b) * 0.08;
    const curve = new THREE.CubicBezierCurve3(a, a.clone().add(new THREE.Vector3(0, arch, 0)), b.clone().add(new THREE.Vector3(0, arch, 0)), b);
    const color = e.change === 'added' ? theme.change.added : e.change === 'removed' ? theme.change.removed : theme.edge[e.kind] ?? theme.edge.other;
    const dashed = e.kind === 'network_allow' || e.change === 'removed' || e.change === 'added' || e.via === 'manual';
    const geo = new LineGeometry();
    geo.setPositions(curve.getPoints(sc.edges.length > EDGE_LIMIT ? 16 : 48).flatMap(v => [v.x, v.y, v.z]));
    const lineMat = new LineMaterial({ color, linewidth: 2, transparent: true, opacity: 0.7, dashed, dashSize: 0.45, gapSize: 0.3, worldUnits: false });
    lineMat.resolution.copy(res);
    lineMat.userData.base = 0.7;
    lineMats.push(lineMat);
    const line = new Line2(geo, lineMat);
    line.computeLineDistances();
    const coneMat = basic(color, 0.9);
    const cone = new THREE.Mesh(CONE, coneMat);
    cone.position.copy(curve.getPoint(0.985));
    cone.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), curve.getTangent(0.985).normalize());
    world.add(line, cone);
    edgeObjs.push({ edge: e, mats: [lineMat, coneMat], objs: [line, cone], mid: curve.getPoint(0.5) });
  }
  renderer.shadowMap.needsUpdate = true;
  applyFocus();
}

// Boxes that are resources show their kind and name; boxes infrawalk makes up
// (subnet tiers, account-wide, outside) show only their translated kind. Both
// carry the number of resources inside and a badge when some failed.
function boxLabel(b: Box, s: { total: number; failed: number } | undefined, color: string): string {
  const kind = esc(boxKindLabel(b));
  const head = b.info ? `<span class="k" style="--c:${color}">${kind}</span><b>${esc(b.title)}</b>` : `<span class="k" style="--c:${color}">${kind}</span>`;
  const count = s ? `<span class="n">${s.total}</span>` : '';
  const failed = s?.failed ? `<span class="f">${esc(t().failedCount(s.failed))}</span>` : '';
  const gap = gapsOf(b.id).length ? `<span class="g">⚠ ${esc(t().gapBadge)}</span>` : '';
  return head + count + failed + gap;
}

function gapsOf(accountKey: string) {
  return (st.doc?.gaps ?? []).filter(g => g.account === accountKey);
}

function boxKindLabel(b: Box): string {
  const tr = t();
  if (b.kind === 'account' && b.provider) return tr.provider[b.provider] ?? `${b.provider} · ${tr.boxKind.account}`;
  return tr.boxKind[b.kind] ?? b.kind;
}

function boxTitle(b: Box | undefined): string {
  if (!b) return '';
  return b.info ? b.title : boxKindLabel(b);
}

function anchor(key: string): THREE.Vector3 | null {
  const p = lay.points.get(key);
  if (p && nodeObjs.has(key)) return new THREE.Vector3(p.x, p.y + 1.2, p.z);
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
  const hay = [info.title, info.key, info.id, ...info.details.map(d => d.value), info.credentials?.taskRole,
    info.credentials?.executionRole, ...(info.credentials?.secrets ?? [])].join(' ').toLowerCase();
  return hay.includes(q.toLowerCase());
}

function setOpacity(mats: THREE.Material[], factor: number) {
  for (const m of mats) m.opacity = (m.userData.base as number) * factor;
}

// Connection kinds the person turned off in the panel.
const hiddenKinds = new Set<string>();
// Most connections listed per kind in the panel.
const LIST_LIMIT = 40;
// Above this many connections in view, lines are bundled per box (one thick
// line with a count) until a resource is selected or hovered: hundreds of
// single lines are unreadable and slow.
const EDGE_LIMIT = 150;
const bundleGroup = new THREE.Group();
let bundleMats: LineMaterial[] = [];

function applyFocus() {
  const sc = scene();
  // Only a selected resource (not a selected box) lights up its connections;
  // without a selection, the resource under the mouse does.
  const sel = nodeObjs.has(st.selected) ? st.selected : '';
  const hov = !sel && nodeObjs.has(hovered) ? hovered : '';
  const neighbors = new Set<string>();
  if (sel) {
    neighbors.add(sel);
    for (const e of sc.edges) {
      if (e.from === sel) neighbors.add(e.to);
      if (e.to === sel) neighbors.add(e.from);
    }
  }
  for (const [key, o] of nodeObjs) {
    const inFocus = inside(o.node.box, st.focus);
    const lit = (sel ? neighbors.has(key) : inFocus) && matches(o.node, st.query);
    setOpacity(o.mats, lit ? 1 : sel ? SEL_DIM : DIM);
    const showLabel = sel ? neighbors.has(key) : inFocus || (st.query !== '' && lit);
    o.label.classList.toggle('hide', !showLabel);
    o.label.classList.toggle('sel', key === sel);
  }
  const context = new Set<string>();
  for (const k of neighbors) {
    const n = nodeObjs.get(k)?.node;
    for (const a of ancestors(n ? n.box : k)) context.add(a);
  }
  const focusDepth = st.focus ? (lay.depth.get(st.focus) ?? 0) : 0;
  for (const [id, o] of boxObjs) {
    const within = inside(id, st.focus) || ancestors(st.focus).includes(id);
    const lit = !sel && within;
    // With a resource selected, boxes that hold it or what it connects to
    // stay as context; the rest nearly disappear.
    setOpacity(o.mats, lit || neighbors.has(id) ? 1 : sel ? (context.has(id) ? 0.5 : 0.12) : 0.35);
    const depth = lay.depth.get(id) ?? 0;
    o.label.classList.toggle('hide', !(within && depth <= focusDepth + 2));
    o.label.classList.toggle('dim', !within);
  }
  const shown = edgeObjs.filter(o => !hiddenKinds.has(o.edge.kind) && edgeInView(o.edge));
  const bundled = !sel && shown.length > EDGE_LIMIT;
  for (const o of edgeObjs) {
    const touches = sel ? o.edge.from === sel || o.edge.to === sel : true;
    const inView = edgeInView(o.edge);
    let factor = sel ? (touches ? 1.6 : 0) : inView ? 1 : 0.15;
    (o.mats[0] as LineMaterial).linewidth = sel && touches ? 3.5 : 2;
    if (hov) factor = o.edge.from === hov || o.edge.to === hov ? 1.6 : Math.min(factor, 0.25);
    // Bundled maps draw only the hovered resource's own lines; big maps skip
    // faint lines outside the focus.
    if (bundled && !(hov && (o.edge.from === hov || o.edge.to === hov))) factor = 0;
    if (edgeObjs.length > EDGE_LIMIT && !inView && !(sel && touches)) factor = 0;
    if (hiddenKinds.has(o.edge.kind)) factor = 0;
    setOpacity(o.mats, factor);
    for (const x of o.objs) x.visible = factor > 0;
  }
  drawBundles(bundled ? shown.map(o => o.edge) : [], hov ? 0.35 : 1);
  markSelection(sel);
  labelsDirty = true;
  requestRender();
}

// pathOf lists the boxes from the top down to key, then key itself.
function pathOf(key: string): string[] {
  const n = nodeObjs.get(key)?.node;
  const path = ancestors(n ? n.box : key);
  return path[path.length - 1] === key ? path : [...path, key];
}

// ends is what each end of a connection stands for in its bundle: the two
// boxes (or resources) right below the deepest box both ends share. A
// cluster's services reaching databases in the same subnet tier bundle as
// cluster -> database; services in different VPCs bundle as VPC -> VPC.
function ends(e: Edge): [string, string] {
  const a = pathOf(e.from), b = pathOf(e.to);
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  return [a[Math.min(i, a.length - 1)], b[Math.min(i, b.length - 1)]];
}

function drawBundles(edges: Edge[], fade: number) {
  bundleGroup.traverse(o => {
    const m = o as THREE.Mesh;
    m.geometry?.dispose();
    (m.material as THREE.Material | undefined)?.dispose();
  });
  bundleGroup.clear();
  bundleMats = [];
  const pairs = new Map<string, { from: string; to: string; kinds: Map<string, number>; n: number }>();
  for (const e of edges) {
    const [a, b] = ends(e);
    if (a === b) continue;
    const k = `${a}\u0000${b}`;
    const p = pairs.get(k) ?? { from: a, to: b, kinds: new Map(), n: 0 };
    p.n++;
    p.kinds.set(e.kind, (p.kinds.get(e.kind) ?? 0) + 1);
    pairs.set(k, p);
  }
  const res = new THREE.Vector2();
  renderer.getSize(res);
  for (const p of pairs.values()) {
    const a = anchor(p.from), b = anchor(p.to);
    if (!a || !b) continue;
    const kind = [...p.kinds].sort((x, y) => y[1] - x[1])[0][0];
    const color = theme.edge[kind] ?? theme.edge.other;
    const arch = 2 + a.distanceTo(b) * 0.1;
    const curve = new THREE.CubicBezierCurve3(a, a.clone().add(new THREE.Vector3(0, arch, 0)), b.clone().add(new THREE.Vector3(0, arch, 0)), b);
    const geo = new LineGeometry();
    geo.setPositions(curve.getPoints(32).flatMap(v => [v.x, v.y, v.z]));
    const mat = new LineMaterial({ color, linewidth: Math.min(9, 2 + Math.log2(p.n) * 1.4), transparent: true, opacity: 0.8 * fade, worldUnits: false });
    mat.resolution.copy(res);
    bundleMats.push(mat);
    bundleGroup.add(new Line2(geo, mat));
    if (p.n < 2) continue; // a single connection needs no count
    const div = document.createElement('div');
    div.className = 'bundle';
    div.textContent = `×${p.n}`;
    div.style.setProperty('--c', color);
    const tag = new CSS2DObject(div);
    tag.position.copy(curve.getPoint(0.5));
    bundleGroup.add(tag);
  }
  if (bundleGroup.parent !== world) world.add(bundleGroup);
}

// markSelection puts a ring under the selected resource and a tag with the
// connection kind on each of its lines.
const selectionGroup = new THREE.Group();
function markSelection(sel: string) {
  selectionGroup.traverse(o => {
    const m = o as THREE.Mesh;
    if (!m.geometry?.userData.shared) m.geometry?.dispose();
    (m.material as THREE.Material | undefined)?.dispose();
  });
  selectionGroup.clear();
  const p = sel ? lay.points.get(sel) : undefined;
  if (!p) return;
  const ring = new THREE.Mesh(SEL_RING, basic(getComputedStyle(document.documentElement).getPropertyValue('--accent').trim() || '#2f6beb', 0.95, { side: THREE.DoubleSide }));
  ring.rotation.x = -Math.PI / 2;
  ring.position.set(p.x, p.y + 0.02, p.z);
  selectionGroup.add(ring);
  const tr = t();
  for (const o of edgeObjs) {
    if (o.edge.from !== sel && o.edge.to !== sel) continue;
    if (hiddenKinds.has(o.edge.kind)) continue;
    const div = document.createElement('div');
    div.className = 'ekind';
    div.textContent = tr.edgeKind[o.edge.kind] ?? o.edge.kind;
    div.style.setProperty('--c', theme.edge[o.edge.kind] ?? theme.edge.other);
    const tag = new CSS2DObject(div);
    tag.position.copy(o.mid);
    selectionGroup.add(tag);
  }
  if (selectionGroup.parent !== world) world.add(selectionGroup);
}

function edgeInView(e: Edge): boolean {
  return !st.focus || [e.from, e.to].some(k => {
    const n = nodeObjs.get(k)?.node;
    return n ? inside(n.box, st.focus) : inside(k, st.focus);
  });
}

function select(key: string) {
  st.selected = key;
  const n = nodeByKey(key);
  if (n && !inside(n.box, st.focus)) st.focus = n.box;
  syncHash();
  if (n) flyToSelection(key);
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
  if (st.selected) { st.selected = ''; fly(st.focus); applyFocus(); renderPanel(); syncHash(); return; }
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
  flyTo(boxId && lay.rects.has(boxId) ? frame(lay.rects.get(boxId)!) : whole, instant);
}

// flyToSelection frames a selected resource with everything it connects to,
// wherever those sit, so its connections are on screen at once.
function flyToSelection(key: string) {
  const pts: THREE.Vector3[] = [];
  const add = (k: string) => {
    const p = lay.points.get(k);
    if (p && nodeObjs.has(k)) { pts.push(new THREE.Vector3(p.x, p.y, p.z)); return; }
    const r = lay.rects.get(k);
    if (r) pts.push(new THREE.Vector3(r.x0, r.floor, r.z0), new THREE.Vector3(r.x1, r.floor, r.z1));
  };
  add(key);
  for (const e of scene().edges) {
    if (hiddenKinds.has(e.kind)) continue;
    if (e.from === key) add(e.to);
    if (e.to === key) add(e.from);
  }
  if (!pts.length) return;
  const PAD = 3;
  let x0 = Infinity, z0 = Infinity, x1 = -Infinity, z1 = -Infinity, y0 = Infinity, y1 = -Infinity;
  for (const p of pts) { x0 = Math.min(x0, p.x); z0 = Math.min(z0, p.z); x1 = Math.max(x1, p.x); z1 = Math.max(z1, p.z); y0 = Math.min(y0, p.y); y1 = Math.max(y1, p.y); }
  const target = frame({ x0: x0 - PAD, z0: z0 - PAD, x1: x1 + PAD, z1: z1 + PAD, y: y0, floor: y1 });
  target.span = Math.max(target.span, 7);
  flyTo(target);
}

function flyTo(target: { center: THREE.Vector3; span: number }, instant = false) {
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
  for (const m of [...lineMats, ...bundleMats]) m.resolution.set(r.width, r.height);
  requestRender();
  const aspect = r.width / Math.max(1, r.height);
  camera.left = -baseSpan * aspect; camera.right = baseSpan * aspect; camera.top = baseSpan; camera.bottom = -baseSpan;
  camera.updateProjectionMatrix();
}
new ResizeObserver(resize).observe(stage);

// ── label declutter ─────────────────────────────────────────────────────────
// Labels that would cover each other are not all shown: the more important one
// wins, the rest fade out until zooming in makes room (as map apps do).
// Order: selected or hovered resource, the focused box and its parents,
// shallower boxes, search matches, failed resources, the other resources.
let labelsDirty = true;
let hovered = '';
let lastView = '';
const LABEL_GAP = 4;

interface LabelItem { el: HTMLDivElement; p: number; box: boolean }

function labelOrder(): LabelItem[] {
  const items: LabelItem[] = [];
  const path = new Set(ancestors(st.focus));
  for (const [id, o] of boxObjs) {
    if (o.label.classList.contains('hide')) continue;
    const depth = lay.depth.get(id) ?? 0;
    items.push({ el: o.label, p: id === st.focus ? 900 : path.has(id) ? 800 - depth : 600 - depth * 10, box: true });
  }
  for (const [key, o] of nodeObjs) {
    if (o.label.classList.contains('hide') && key !== hovered) continue;
    let p = key === st.selected ? 1000 : key === hovered ? 950 : 300;
    if (p === 300) {
      if (st.query && matches(o.node, st.query)) p += 100;
      if (o.node.health === 'failed') p += 60;
      else if (o.node.health === 'pending') p += 30;
    }
    items.push({ el: o.label, p, box: false });
  }
  return items.sort((a, b) => b.p - a.p);
}

interface Area { left: number; right: number; top: number; bottom: number }

// Before hiding a label, try moving it one row up or down (box labels) or one
// row down (resource labels, which sit under their icon).
function declutter() {
  const placed: Area[] = [];
  const g = LABEL_GAP;
  const free = (a: Area) => !placed.some(q => a.left < q.right + g && a.right + g > q.left && a.top < q.bottom + g && a.bottom + g > q.top);
  for (const { el, box } of labelOrder()) {
    const r = el.getBoundingClientRect();
    if (!r.width) continue;
    const shift = parseFloat(el.style.marginTop) || 0;
    const row = r.height + g;
    const tries = box ? [0, -row, row] : [0, row];
    const at = tries.find(dy => free({ left: r.left, right: r.right, top: r.top - shift + dy, bottom: r.bottom - shift + dy }));
    el.classList.toggle('clutter', at === undefined);
    el.style.marginTop = at ? `${at}px` : '';
    if (at !== undefined) placed.push({ left: r.left, right: r.right, top: r.top - shift + at, bottom: r.bottom - shift + at });
  }
}

function setHovered(key: string) {
  if (key === hovered) return;
  nodeObjs.get(hovered)?.label.classList.remove('hover');
  hovered = key;
  nodeObjs.get(hovered)?.label.classList.add('hover');
  if (!nodeObjs.has(st.selected)) applyFocus();
  labelsDirty = true;
}

// The scene is drawn only when something changed (camera, focus, opacity,
// size): an idle map costs nothing, which matters on big maps and laptops.
let needsRender = true;
function requestRender() { needsRender = true; }

renderer.setAnimationLoop(() => {
  controls.update();
  const view = `${camera.position.toArray().map(v => v.toFixed(3))}|${camera.zoom.toFixed(4)}|${stage.clientWidth}x${stage.clientHeight}`;
  if (view !== lastView) { lastView = view; labelsDirty = true; needsRender = true; }
  if (needsRender) {
    needsRender = false;
    renderer.render(world3, camera);
    labelRenderer.render(world3, camera);
  }
  if (labelsDirty) { labelsDirty = false; declutter(); }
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
  setHovered(hit.node ?? '');
});
renderer.domElement.addEventListener('pointerleave', () => setHovered(''));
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
    panel.innerHTML = `<h2>${esc(boxTitle(box) || st.doc?.title || 'infrawalk')}</h2>${overview()}<p>${tr.pickHint}</p>${connectionList()}${legend()}<p class="muted">${tr.readOnly}</p>`;
    return;
  }
  const badges = [tr.kind[info.kind] ?? info.kind, tr.origin[info.origin]].map(b => `<span class="badge">${esc(b)}</span>`);
  if (info.change) badges.push(`<span class="badge ${info.change}">${esc(tr.change[info.change])}</span>`);
  if (info.health) badges.unshift(`<span class="badge ${info.health}">${esc(tr.health[info.health])}</span>`);
  const sys = st.doc?.systems?.find(s => s.name === info.system);
  let html = `<h2>${esc(info.title)}</h2><div class="badges">${badges.join('')}</div>`;
  if (info.id) html += `<div class="awsid"><code>${esc(info.id)}</code><button data-copy="${esc(info.id)}">${tr.copy}</button></div>`;
  if (sys) html += `<p><span class="swatch" style="background:${esc(sys.color)}"></span>${tr.system}: ${esc(sys.title || sys.name)}</p>`;
  const gaps = gapsOf(info.key);
  if (gaps.length) {
    html += `<h3>⚠ ${esc(tr.gapTitle)}</h3><div class="gap"><ul>${gaps.flatMap(g => g.skipped.map(s => `<li>${esc(s)}</li>`)).join('')}</ul><small>${esc(tr.gapHint)}</small></div>`;
  }
  html += addresses(info);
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
  const out = edges.filter(e => e.from === info.key), inc = edges.filter(e => e.to === info.key);
  // A box (account, VPC, project, cluster) rarely has connections of its
  // own: show what it holds and the connections inside it instead.
  if (boxById(info.key) && info.key === st.focus) {
    if (out.length) html += `<h3>${tr.outgoing}</h3>${conn(out, e => e.to)}`;
    if (inc.length) html += `<h3>${tr.incoming}</h3>${conn(inc, e => e.from)}`;
    html += `<h3>${tr.inside}</h3>${overview()}${connectionList()}`;
    panel.innerHTML = html;
    return;
  }
  html += `<h3>${tr.outgoing}</h3>${conn(out, e => e.to)}`;
  html += `<h3>${tr.incoming}</h3>${conn(inc, e => e.from)}`;
  panel.innerHTML = html;
}

// overview counts what the focused box holds.
function overview(): string {
  const tr = t();
  const sc = scene();
  const nodes = sc.nodes.filter(n => !n.hidden && inside(n.box, st.focus)).length;
  const edges = sc.edges.filter(edgeInView);
  const written = edges.filter(e => e.via === 'manual' || !e.observed).length;
  return `<p class="stats"><b>${esc(tr.summary(nodes, edges.length))}</b><br><small>${esc(tr.found(edges.length - written, written))}</small></p>`;
}

// connectionList groups the connections in view by kind: each kind can be
// opened to list them, and unticked to hide them on the map.
function connectionList(): string {
  const tr = t();
  const byKind = new Map<string, Edge[]>();
  for (const e of scene().edges.filter(edgeInView)) {
    byKind.set(e.kind, [...(byKind.get(e.kind) ?? []), e]);
  }
  if (!byKind.size) return '';
  const kinds = [...byKind.keys()].sort((a, b) => byKind.get(b)!.length - byKind.get(a)!.length);
  const groups = kinds.map(kind => {
    const list = byKind.get(kind)!;
    const rows = list.slice(0, LIST_LIMIT).map(e => `<li>${link(e.from)} → ${link(e.to)}${e.via ? ` <small>${esc(e.via)}</small>` : ''}</li>`).join('');
    const more = list.length > LIST_LIMIT ? `<li><small>${esc(tr.more(list.length - LIST_LIMIT))}</small></li>` : '';
    const color = theme.edge[kind] ?? theme.edge.other;
    return `<details class="ek"><summary><input type="checkbox" data-kind="${esc(kind)}"${hiddenKinds.has(kind) ? '' : ' checked'}>` +
      `<span class="swatch" style="background:${esc(color)}"></span>${esc(tr.edgeKind[kind] ?? kind)} <small>${list.length}</small></summary><ul>${rows}${more}</ul></details>`;
  });
  return `<h3>${tr.connections}</h3><p class="muted">${tr.connectionsHint}</p>${groups.join('')}`;
}

// addresses are the public names a resource answers on (routes, URLs, an
// internet-facing load balancer), as links.
function addresses(info: Info): string {
  const want = new Set(['routes', 'url']);
  if (info.kind === 'load_balancer' && info.details.some(d => d.label === 'scheme' && d.value === 'internet-facing')) want.add('dns_name');
  const hosts = info.details.filter(d => want.has(d.label)).flatMap(d => d.value.split(/[\s,]+/)).filter(v => /^[a-z0-9*][\w.*-]*\.[a-z]{2,}(\/\S*)?$/i.test(v.replace(/^https?:\/\//, '')));
  if (!hosts.length) return '';
  const href = (v: string) => (/^https?:\/\//.test(v) ? v : `https://${v.replace(/\/\*$/, '')}`);
  return `<h3>${t().addresses}</h3><ul class="addr">${[...new Set(hosts)].map(h => `<li>${h.includes('*') ? `<code>${esc(h)}</code>` : `<a href="${esc(href(h))}" target="_blank" rel="noopener noreferrer">${esc(h)}</a>`}</li>`).join('')}</ul>`;
}

function legend(): string {
  const systems = st.doc?.systems ?? [];
  if (!systems.length) return '';
  return `<h3>${t().system}</h3>` + systems.map(s => `<p><span class="swatch" style="background:${esc(s.color)}"></span>${esc(s.title || s.name)}</p>`).join('');
}

$('errors').addEventListener('click', ev => {
  const go = (ev.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
  if (go && boxById(go)) goTo(go, go);
});

$('panel').addEventListener('change', ev => {
  const box = ev.target as HTMLInputElement;
  const kind = box.dataset.kind;
  if (!kind) return;
  if (box.checked) hiddenKinds.delete(kind); else hiddenKinds.add(kind);
  applyFocus();
});

$('panel').addEventListener('click', ev => {
  // Ticking a kind's box must not also open or close its list.
  if ((ev.target as HTMLElement).dataset.kind) ev.stopPropagation();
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
$('theme').addEventListener('click', () => {
  theme = theme.name === 'light' ? DARK : LIGHT;
  saveTheme(theme);
  applyTheme();
  renderChrome();
  build();
});

function renderChrome() {
  const tr = t();
  $('lang').textContent = tr.language;
  $('theme').textContent = theme.name === 'light' ? tr.themeDark : tr.themeLight;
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
  const gaps = doc.gaps ?? [];
  if (doc.errors.length) parts.push(`${tr.errors}${doc.errors.map(e => `<code>${esc(e)}</code>`).join('')}`);
  if (gaps.length) {
    const items = gaps.map(g => `<li>${g.account ? link(g.account, `${g.type} “${g.source}”`) : esc(`${g.type} “${g.source}”`)}: ${esc(g.skipped.join(' · '))}</li>`);
    parts.push(`<b>⚠ ${esc(tr.gapsBanner)}</b><ul>${items.join('')}</ul>`);
  } else if (!doc.errors.length && doc.warnings) parts.push(esc(tr.warnings(doc.warnings)));
  el.innerHTML = parts.join('');
  el.hidden = parts.length === 0;
  el.classList.toggle('warn', !doc.errors.length);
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
  if (first && nodeObjs.has(st.selected)) flyToSelection(st.selected);
  renderPanel();
}

renderChrome();
void load(true);
const events = new EventSource(API_EVENTS);
events.addEventListener('change', () => { void load(false); });
