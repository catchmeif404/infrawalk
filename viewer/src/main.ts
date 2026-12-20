// infrawalk viewer: draws the scene the server built, read-only.
// Walk into boxes (account ⊃ VPC ⊃ subnet ⊃ cluster ⊃ service), select a
// resource to see its panel and light up its connections, switch to a target.
import * as THREE from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { CSS2DObject, CSS2DRenderer } from 'three/addons/renderers/CSS2DRenderer.js';
import '@fontsource/outfit/latin-500.css';
import '@fontsource/outfit/latin-600.css';
import '@fontsource/outfit/latin-700.css';
import '@fontsource/jetbrains-mono/latin-500.css';
import '@fontsource/jetbrains-mono/latin-600.css';
import './style.css';
import { captureMap } from './image';
import { githubCopy } from './github';
import { showAI, showExport, showImport, openGitHub } from './transfer';
import { glyph } from './glyph';
import { t, toggleLang } from './i18n';
import { initQuality } from './qualityDialog';
import { Line2 } from 'three/addons/lines/Line2.js';
import { LineGeometry } from 'three/addons/lines/LineGeometry.js';
import { LineMaterial } from 'three/addons/lines/LineMaterial.js';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { selectedEdges, traceSelection } from './routes';
import { iconKind } from './sculpt';
import { makeIcon, shared, statusLight, type Icon } from './icons';
import { renderPanel as panelHTML } from './panel';
import { fitSpan, layout, withoutDNS, type Layout, type Rect } from './layout';
import { DARK, initialTheme, LIGHT, saveTheme, type Theme } from './theme';
import { eventsURL, readHeaders, renamedKey, send, takeToken, typing, type EditOp, type EditReply } from './edit';
import type { Box, Document, Edge, Info, Node, Scene } from './types';

// ── constants ───────────────────────────────────────────────────────────────
const showroom = import.meta.env.MODE === 'showroom';
const API_SCENE = showroom ? './store.json' : './api/scene';
const API_EVENTS = './api/events';
const CURRENT = 'current';
// A work space scene is named SPACE + its folder name (docs/SPACES.md); any
// other name but CURRENT is a target.
const SPACE = 'space:';
const spaceOf = (name = st.sceneName) => (name.startsWith(SPACE) ? name.slice(SPACE.length) : '');
const targetOf = (name = st.sceneName) => (name !== CURRENT && !name.startsWith(SPACE) ? name : '');
// Keys of resources a compared space lacks: drawn, never edited.
const GHOST = 'removed:';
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
// Edit mode (serve --edit): on or off, and what the last edit left.
const ed = { on: false, version: '', changed: [] as string[], undo: 0 };
// The token arrives in the address; take it out before the address is read.
if (!showroom) takeToken();

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const esc = (s: unknown) => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);

function fullScene(): Scene {
  const doc = st.doc!;
  const sp = spaceOf();
  if (sp) return doc.spaces?.find(s => s.name === sp) ?? doc.current;
  return doc.targets.find(s => s.name === st.sceneName) ?? doc.current;
}

const architecture = new WeakMap<Scene, Scene>();
let showDNS = false;
let imported = false;

function scene(): Scene {
  const source = fullScene();
  if (showDNS) return source;
  let visible = architecture.get(source);
  if (!visible) {
    visible = withoutDNS(source);
    architecture.set(source, visible);
  }
  return visible;
}

function revealDNS(key: string) {
  if (showDNS || !key || !fullScene().nodes.some(n => n.key === key && n.kind === 'dns_record')) return;
  showDNS = true;
  renderScenes();
  build();
  fly(st.focus, true);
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
interface NodeObj { icon: Icon; node: Node; group: THREE.Group; mats: THREE.Material[]; label: HTMLDivElement; picker: THREE.Mesh }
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
  const center = new THREE.Vector3((x0 + x1) / 2, -0.02, (z0 + z1) / 2);
  world.add(dotGrid(center, size, Math.max(x1 - x0, z1 - z0) / 2));
  const floor = new THREE.Mesh(new THREE.PlaneGeometry(size, size), new THREE.ShadowMaterial({ opacity: theme.name === 'light' ? 0.12 : 0.3 }));
  floor.rotation.x = -Math.PI / 2;
  floor.position.copy(center).setY(-0.03);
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

// The floor is a quiet dot grid (docs/BRAND.md 6): one dot every DOT_STEP
// units, a stronger one every DOT_MAJOR, fading into the background beyond
// the map so the edge of the floor is never seen.
const DOT_STEP = 2;
const DOT_MAJOR = 5;
function dotGrid(center: THREE.Vector3, size: number, mapRadius: number): THREE.Points {
  const half = Math.floor(size / 2 / DOT_STEP) * DOT_STEP;
  const pos: number[] = [];
  const col: number[] = [];
  const bg = new THREE.Color(theme.background), minor = new THREE.Color(theme.grid), major = new THREE.Color(theme.gridMajor);
  const c = new THREE.Color();
  const fade = Math.max(12, mapRadius * 0.5);
  for (let x = -half, i = 0; x <= half; x += DOT_STEP, i++) {
    for (let z = -half, j = 0; z <= half; z += DOT_STEP, j++) {
      const d = Math.max(0, Math.hypot(x, z) - mapRadius - 4);
      const t = Math.min(1, d / fade);
      if (t >= 1) continue;
      c.copy(i % DOT_MAJOR === 0 && j % DOT_MAJOR === 0 ? major : minor).lerp(bg, t);
      pos.push(center.x + x, center.y, center.z + z);
      col.push(c.r, c.g, c.b);
    }
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3));
  geo.setAttribute('color', new THREE.Float32BufferAttribute(col, 3));
  return new THREE.Points(geo, new THREE.PointsMaterial({ size: 2.2, sizeAttenuation: false, vertexColors: true }));
}

/** Counts of resources under each box, and how many failed. */
function boxStats(sc: Scene): Map<string, { total: number; failed: number }> {
  const out = new Map<string, { total: number; failed: number }>();
  const parent = new Map(sc.boxes.map(b => [b.id, b.parent ?? '']));
  for (const n of sc.nodes) {
    if (n.hidden || n.change === 'removed') continue;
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
    const slabMat = new THREE.MeshStandardMaterial({ color: b.change === 'removed' ? theme.removedFill : style.fill, roughness: 0.95, transparent: true, opacity: style.opacity });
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
    if (b.info) label.dataset.box = b.id;
    boxObjs.set(b.id, { box: b, rect: r, mats, label, slab });
  }

  for (const n of sc.nodes) {
    const p = lay.points.get(n.key);
    if (!p || n.hidden) continue;
    const icon = makeIcon(iconKind(n), theme, n.change === 'removed', compactIcons);
    const group = icon.group;
    group.position.set(p.x, p.y, p.z);
    group.scale.setScalar(iconScale);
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
    label.dataset.key = n.key;
    nodeObjs.set(n.key, { icon, node: n, group, mats, label, picker });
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
// (account-wide, outside) show only their translated kind. Both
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
  if (b.kind === 'subnet') {
    const internet = b.info?.details.find(d => d.label === 'internet')?.value;
    if (internet === 'true') return tr.boxKind.public;
    if (internet === 'false') return tr.boxKind.private;
  }
  if (b.kind === 'account' && b.provider) return tr.provider[b.provider] ?? `${b.provider} · ${tr.boxKind.account}`;
  return tr.boxKind[b.kind] ?? b.kind;
}

function boxTitle(b: Box | undefined): string {
  if (!b) return '';
  return b.info ? b.title : boxKindLabel(b);
}

function anchor(key: string): THREE.Vector3 | null {
  const p = lay.points.get(key);
  const obj = nodeObjs.get(key);
  if (p && obj) return new THREE.Vector3(p.x, p.y + obj.icon.height, p.z);
  const r = lay.rects.get(key);
  if (r) return new THREE.Vector3((r.x0 + r.x1) / 2, r.floor + 0.3, (r.z0 + r.z1) / 2);
  return null;
}

// ── tree helpers ────────────────────────────────────────────────────────────
function boxById(id: string): Box | undefined { return scene().boxes.find(b => b.id === id); }
function nodeByKey(key: string): Node | undefined { return fullScene().nodes.find(n => n.key === key); }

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
const hiddenKinds = new Set<string>(['network_allow']);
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
  const highlighted = selectedEdges(sc, sel, hiddenKinds);
  const neighbors = new Set<string>();
  if (sel) {
    neighbors.add(sel);
    for (const e of highlighted) {
      neighbors.add(e.from);
      neighbors.add(e.to);
    }
  }
  for (const [key, o] of nodeObjs) {
    const inFocus = inside(o.node.box, st.focus);
    const lit = (sel ? neighbors.has(key) : inFocus) && matches(o.node, st.query);
    setOpacity(o.mats, lit ? 1 : sel ? SEL_DIM : DIM);
    const showLabel = sel ? neighbors.has(key) || (ed.on && inFocus) : inFocus || (st.query !== '' && lit);
    o.label.classList.toggle('hide', !showLabel);
    o.label.classList.toggle('sel', key === sel);
    o.label.classList.toggle('on-path', !!sel && neighbors.has(key));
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
  // The whole map starts quiet: connections are bundled between the boxes
  // whose labels show (accounts and their VPCs). Inside a box they are drawn
  // one by one unless there are too many.
  const overview = !st.focus;
  const bundled = !sel && (overview || shown.length > EDGE_LIMIT);
  for (const o of edgeObjs) {
    const touches = !sel || highlighted.has(o.edge);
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
  drawBundles(bundled ? shown.map(o => o.edge) : [], (hov ? 0.35 : 1) * (overview ? 0.6 : 1), overview ? OVERVIEW_DEPTH : Infinity);
  markSelection(sel, highlighted);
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
// With a depth, each end stops at that many boxes from the top: on the whole
// map, connections inside one VPC are not drawn at all until hovered.
function ends(e: Edge, depth = Infinity): [string, string] {
  const a = pathOf(e.from), b = pathOf(e.to);
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  return [a[Math.min(i, a.length - 1, depth - 1)], b[Math.min(i, b.length - 1, depth - 1)]];
}

// Box levels shown on the whole map: accounts and what sits right inside them.
const OVERVIEW_DEPTH = 2;

function drawBundles(edges: Edge[], fade: number, depth = Infinity) {
  bundleGroup.traverse(o => {
    const m = o as THREE.Mesh;
    m.geometry?.dispose();
    (m.material as THREE.Material | undefined)?.dispose();
  });
  bundleGroup.clear();
  bundleMats = [];
  const pairs = new Map<string, { from: string; to: string; kinds: Map<string, number>; n: number }>();
  for (const e of edges) {
    const [a, b] = ends(e, depth);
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
function markSelection(sel: string, highlighted: Set<Edge>) {
  selectionGroup.traverse(o => {
    const m = o as THREE.Mesh;
    if (!m.geometry?.userData.shared) m.geometry?.dispose();
    (m.material as THREE.Material | undefined)?.dispose();
  });
  selectionGroup.clear();
  const p = sel ? lay.points.get(sel) : undefined;
  if (!p) return;
  const ring = new THREE.Mesh(SEL_RING, basic(theme.accent, 0.95, { side: THREE.DoubleSide }));
  ring.rotation.x = -Math.PI / 2;
  ring.position.set(p.x, p.y + 0.02, p.z);
  selectionGroup.add(ring);
  const tr = t();
  // In edit mode a + above the selected resource starts a new connection.
  const obj = nodeObjs.get(sel);
  if (ed.on && obj && !sel.startsWith(GHOST)) {
    const handle = document.createElement('button');
    handle.type = 'button';
    handle.className = 'connect-handle';
    handle.textContent = '+';
    handle.title = tr.connectHandle;
    handle.setAttribute('aria-label', tr.connectHandle);
    handle.addEventListener('pointerdown', ev => { ev.stopPropagation(); ev.preventDefault(); startConnect(sel); });
    const tag = new CSS2DObject(handle);
    const top = obj.group.position.y + (obj.group.children.length ? new THREE.Box3().setFromObject(obj.group).max.y - obj.group.position.y : 1.5);
    tag.position.set(p.x, top + 0.5, p.z);
    selectionGroup.add(tag);
  }
  for (const o of edgeObjs) {
    if (!highlighted.has(o.edge)) continue;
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
  revealDNS(key);
  showPanel(true);
  st.selected = key;
  const n = nodeByKey(key);
  const outside = n && !inside(n.box, st.focus);
  if (outside) st.focus = n.box;
  syncHash();
  if (n && (!ed.on || n.kind === 'website' || n.kind === 'service' && traceSelection(scene(), key, hiddenKinds).websites.length)) flyToSelection(key);
  else if (outside) fly(n.box);
  applyFocus();
  renderPanel();
  renderCrumbs();
}

function goTo(boxId: string, selectKey = '') {
  showPanel(true);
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
  // Fit the projected slabs, rather than the empty corners of the scene's
  // bounding box. Labels near the right edge are shifted by declutter().
  const rects = r ? [r] : [...lay.rects.values()];
  const right = new THREE.Vector3(1, 0, -1).normalize();
  const up = new THREE.Vector3().crossVectors(ISO, right);
  const bounds = new THREE.Box2();
  for (const q of rects) {
    for (const x of [q.x0, q.x1]) for (const z of [q.z0, q.z1]) {
      for (const y of [q.y, q.floor + 3]) {
        const point = new THREE.Vector3(x, y, z);
        bounds.expandByPoint(new THREE.Vector2(point.dot(right), point.dot(up)));
      }
    }
  }
  const middle = bounds.getCenter(new THREE.Vector2());
  const center = right.multiplyScalar(middle.x).addScaledVector(up, middle.y);
  const size = bounds.getSize(new THREE.Vector2());
  const rect = stage.getBoundingClientRect();
  const span = bounds.isEmpty() ? 20 : fitSpan(size.x / 2, size.y / 2, rect.width, rect.height);
  return { center, span };
}

let baseSpan = 20;
// Set when the person drags or zooms; a resized window then keeps their view.
let userMoved = false;
function fly(boxId: string, instant = false) {
  userMoved = false;
  const whole = frame(null);
  baseSpan = whole.span;
  resize();
  flyTo(boxId && lay.rects.has(boxId) ? frame(lay.rects.get(boxId)!) : whole, instant);
}

// flyToSelection frames a selected resource with everything it connects to,
// wherever those sit, so its connections are on screen at once.
function flyToSelection(key: string, instant = false) {
  userMoved = false;
  const pts: THREE.Vector3[] = [];
  const add = (k: string) => {
    const p = lay.points.get(k);
    if (p && nodeObjs.has(k)) { pts.push(new THREE.Vector3(p.x, p.y, p.z)); return; }
    const r = lay.rects.get(k);
    if (r) pts.push(new THREE.Vector3(r.x0, r.floor, r.z0), new THREE.Vector3(r.x1, r.floor, r.z1));
  };
  add(key);
  for (const e of selectedEdges(scene(), key, hiddenKinds)) {
    add(e.from);
    add(e.to);
  }
  if (!pts.length) return;
  const PAD = 3;
  let x0 = Infinity, z0 = Infinity, x1 = -Infinity, z1 = -Infinity, y0 = Infinity, y1 = -Infinity;
  for (const p of pts) { x0 = Math.min(x0, p.x); z0 = Math.min(z0, p.z); x1 = Math.max(x1, p.x); z1 = Math.max(z1, p.z); y0 = Math.min(y0, p.y); y1 = Math.max(y1, p.y); }
  const target = frame({ x0: x0 - PAD, z0: z0 - PAD, x1: x1 + PAD, z1: z1 + PAD, y: y0, floor: y1 });
  target.span = Math.max(target.span, 7);
  flyTo(target, instant);
}

let flight = 0;
function flyTo(target: { center: THREE.Vector3; span: number }, instant = false) {
  cancelAnimationFrame(flight);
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
    if (k < 1) flight = requestAnimationFrame(step); else applyFocus();
  };
  flight = requestAnimationFrame(step);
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
// A resized window fits the map again, unless the person moved the camera.
controls.addEventListener('start', () => { cancelAnimationFrame(flight); userMoved = true; });
let lastSize = '';
new ResizeObserver(() => {
  const size = `${stage.clientWidth}x${stage.clientHeight}`;
  if (size === lastSize) return;
  const first = lastSize === '';
  lastSize = size;
  if (first || !st.doc || userMoved) { resize(); return; }
  if (!ed.on && nodeObjs.has(st.selected)) { fly(st.focus, true); flyToSelection(st.selected, true); } else fly(st.focus, true);
}).observe(stage);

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
    if (p === 300 && st.selected && o.label.classList.contains('on-path')) p = 850;
    if (p === 300) {
      if (st.query && matches(o.node, st.query)) p += 100;
      if (o.node.health === 'failed') p += 60;
      else if (o.node.health === 'pending') p += 30;
    }
    items.push({ el: o.label, p, box: false });
  }
  for (const el of $('labels').querySelectorAll<HTMLDivElement>('.ekind, .bundle')) {
    items.push({ el, p: 200, box: false });
  }
  return items.sort((a, b) => b.p - a.p);
}

interface Area { left: number; right: number; top: number; bottom: number }

// Before hiding a label, try moving it one row up or down (box labels) or one
// row down (resource labels, which sit under their icon).
function declutter() {
  const bounds = stage.getBoundingClientRect();
  const placed: Area[] = [];
  const handle = $('labels').querySelector('.connect-handle');
  if (handle) placed.push(handle.getBoundingClientRect());
  const g = LABEL_GAP;
  const free = (a: Area) => !placed.some(q => a.left < q.right + g && a.right + g > q.left && a.top < q.bottom + g && a.bottom + g > q.top);
  for (const { el, box } of labelOrder()) {
    const r = el.getBoundingClientRect();
    if (!r.width) continue;
    const left = r.left - (parseFloat(el.style.marginLeft) || 0);
    const onPath = el.classList.contains('on-path');
    const center = left + r.width / 2;
    const dx = onPath && center >= bounds.left && center <= bounds.right
      ? THREE.MathUtils.clamp(0, bounds.left + 8 - left, bounds.right - 8 - left - r.width)
      : box && left >= bounds.left && left <= bounds.right ? Math.min(0, bounds.right - 8 - left - r.width) : 0;
    el.style.marginLeft = dx ? `${dx}px` : '';
    const shift = parseFloat(el.style.marginTop) || 0;
    const row = r.height + g;
    const tries = onPath ? [0, row, -row, 2 * row, -2 * row, 3 * row, -3 * row] : box ? [0, -row, row] : [0, row];
    const at = tries.find(dy => free({ left: left + dx, right: left + dx + r.width, top: r.top - shift + dy, bottom: r.bottom - shift + dy }));
    el.classList.toggle('clutter', at === undefined);
    el.style.marginTop = at ? `${at}px` : '';
    if (at !== undefined) placed.push({ left: left + dx, right: left + dx + r.width, top: r.top - shift + at, bottom: r.bottom - shift + at });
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

// Icons grow when the camera is far out (the whole map) so kinds stay
// recognisable, and return to their size once you walk into a box. Steps of
// 0.05 keep shadow redraws rare.
const ICON_FAR = 1.35;
let iconScale = 1;
let compactIcons = true;
function scaleIcons() {
  const z = camera.zoom;
  const want = Math.round(Math.min(ICON_FAR, Math.max(1, ICON_FAR - (z - 1) * (ICON_FAR - 1))) * 20) / 20;
  // Hysteresis avoids repeated geometry swaps around the detail threshold.
  const pixels = 1.69 * want * z * stage.clientHeight / (camera.top - camera.bottom);
  const compact = pixels < (compactIcons ? 48 : 40);
  if (compact !== compactIcons) {
    compactIcons = compact;
    for (const o of nodeObjs.values()) o.icon.setCompact(compact);
    renderer.shadowMap.needsUpdate = true;
  }
  if (want === iconScale) return;
  iconScale = want;
  for (const o of nodeObjs.values()) o.group.scale.setScalar(want);
  renderer.shadowMap.needsUpdate = true;
}

// The scene is drawn only when something changed (camera, focus, opacity,
// size): an idle map costs nothing, which matters on big maps and laptops.
let needsRender = true;
function requestRender() { needsRender = true; }

renderer.setAnimationLoop(() => {
  controls.update();
  const view = `${camera.position.toArray().map(v => v.toFixed(3))}|${camera.zoom.toFixed(4)}|${stage.clientWidth}x${stage.clientHeight}`;
  if (view !== lastView) {
    $('zoom').textContent = Math.round(camera.zoom * 100) + '%';
    lastView = view;
    labelsDirty = true;
    needsRender = true;
    scaleIcons();
  }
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

// A new selection starts the panel at the top; a refresh of the same one keeps
// the reader's place.
let panelKey = '';
function renderPanel() {
  if (!st.doc) return;
  highlightExplorer();
  const key = `${st.sceneName}|${st.focus}|${st.selected}`;
  const same = key === panelKey;
  if (!same) { panelKey = key; $('panel').scrollTop = 0; }
  // A field being typed in survives the redraw (a file change redraws the
  // panel while the reader is naming what they just made).
  const active = document.activeElement as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | null;
  const typingIn = same && active && (active.dataset.edit || active.classList.length) && $('panel').contains(active) && /^(INPUT|TEXTAREA|SELECT)$/.test(active.tagName) ? active : null;
  const keep = typingIn ? {
    selector: typingIn.dataset.edit ? `[data-edit="${typingIn.dataset.edit}"]` : `.${typingIn.classList[0]}`,
    value: typingIn.value,
    start: 'selectionStart' in typingIn ? typingIn.selectionStart : null,
    end: 'selectionEnd' in typingIn ? typingIn.selectionEnd : null,
  } : null;
  $('panel').innerHTML = `<button class="close-panel" aria-label="${t().inspectorClose}" title="${t().inspectorClose}">${glyph('x')}</button>` + panelHTML({
    doc: st.doc, scene: scene(), source: fullScene(), imported, focus: st.focus, selected: st.selected, hiddenKinds,
    edgeColor: kind => theme.edge[kind] ?? theme.edge.other,
    nodeColor: kind => theme.node[kind] ?? theme.fallback,
    edgeInView, ancestors, inside, boxKindLabel,
    editable: !!st.doc.editable,
    editing: ed.on && !targetOf(),
    editingTarget: ed.on && !!targetOf(),
    editingSpace: ed.on && !!spaceOf(),
  });
  if (showroom) {
    // A fictional resource must never send visitors to a live cloud console.
    $('panel').querySelectorAll('a[href]').forEach(a => a.replaceWith(a.classList.contains('btn') ? '' : a.textContent ?? ''));
    const step = scene().compared ? 'compare' : st.selected;
    $('tour')?.querySelectorAll('button').forEach(b => {
      b.setAttribute('aria-pressed', String(b.dataset.step === step));
    });
  }
  if (keep) {
    const el = $('panel').querySelector<HTMLInputElement>(keep.selector);
    if (el) {
      el.value = keep.value;
      el.focus();
      if (keep.start !== null && 'setSelectionRange' in el) el.setSelectionRange(keep.start, keep.end ?? keep.start);
    }
  }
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
  if (nodeByKey(st.selected) && (!ed.on || nodeByKey(st.selected)?.kind === 'website')) {
    flyToSelection(st.selected);
  }
  applyFocus();
});

$('panel').addEventListener('click', ev => {
  // Ticking a kind's box must not also open or close its list.
  if ((ev.target as HTMLElement).dataset.kind) ev.stopPropagation();
  const el = ev.target as HTMLElement;
  if (el.closest('.close-panel')) { showPanel(false); return; }
  const go = el.closest<HTMLElement>('[data-go]')?.dataset.go;
  if (go === '') goTo('');
  else if (go) {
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
  const parts = [`<button data-box="">${glyph('grid', 15)}${tr.home}</button>`];
  if (st.doc && st.sceneName !== CURRENT) parts.push(`<span>›</span><button data-box="">${esc(scene().title || scene().name)}</button>`);
  for (const id of ancestors(st.focus)) parts.push(`<span>›</span><button data-box="${esc(id)}">${esc(boxTitle(boxById(id)) || id)}</button>`);
  $('crumbs').innerHTML = parts.join('');
}
$('crumbs').addEventListener('click', ev => {
  const b = (ev.target as HTMLElement).closest<HTMLElement>('[data-box]');
  if (b) goTo(b.dataset.box ?? '');
});

// ── left panel: the current map and the work spaces (docs/SPACES.md 6) ─────
const SIDEBAR_KEY = 'infrawalk.sidebar';
const ICON_MAP = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 21 8v8l-9 5-9-5V8z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><path d="M3 8l9 5 9-5M12 13v8" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg>';
const ICON_SPACE = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 21 8l-9 5-9-5z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><path d="M3 12.5l9 5 9-5M3 16.5l9 5 9-5" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg>';
const ICON_PLAN = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 4h10l4 4v12H5z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><path d="M8 12h8M8 16h5" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>';

// counts are what a compared scene adds, removes and moves.
function counts(s: Scene): { added: number; removed: number; moved: number } {
  const c = { added: 0, removed: 0, moved: 0 };
  const add = (ch?: string) => { if (ch === 'added' || ch === 'removed' || ch === 'moved') c[ch]++; };
  for (const n of s.nodes) if (!n.hidden) add(n.change);
  for (const b of s.boxes) if (b.info) add(b.info.change);
  for (const e of s.edges) if (e.change === 'added') c.added++;
  return c;
}

function sceneRow(name: string, title: string, icon: string, meta: string): string {
  const on = name === st.sceneName;
  return `<button class="sp-row${on ? ' on' : ''}" data-scene="${esc(name)}" aria-current="${on}" title="${esc(title)}">` +
    `<span class="sp-icon">${icon}</span><span class="sp-text"><b>${esc(title)}</b>${meta ? `<small>${meta}</small>` : ''}</span></button>`;
}

// Build once per scene. Selection updates only the active row, so moving
// through dependencies keeps the reader's open branches and scroll position.
function renderExplorer(sc: Scene) {
  const tree = $('explorer');
  const expandedBoxes = new Map([...tree.querySelectorAll<HTMLDetailsElement>('details')].map(d => [d.dataset.id, d.open]));
  const children = new Map<string, Box[]>();
  const nodes = new Map<string, Node[]>();
  for (const b of sc.boxes) {
    const parent = b.parent ?? '';
    if (!children.has(parent)) children.set(parent, []);
    children.get(parent)!.push(b);
  }
  for (const n of sc.nodes) {
    if (n.hidden) continue;
    if (!nodes.has(n.box)) nodes.set(n.box, []);
    nodes.get(n.box)!.push(n);
  }
  function branch(id: string): string {
    const boxes = (children.get(id) ?? []).map(b => {
      const title = esc(boxTitle(b));
      const expanded = expandedBoxes.get(b.id) ?? (sc.nodes.length < 100 && (b.kind === 'account' || b.kind === 'vpc' || b.kind === 'subnet' || b.kind === 'cluster'));
      return `<details data-id="${esc(b.id)}" ${expanded ? 'open' : ''}><summary>${glyph('right', 13)}` +
        `<button data-go="${esc(b.id)}" title="${title}">${glyph(b.kind)}<span>${title}</span></button></summary>` +
        `<div>${branch(b.id)}</div></details>`;
    });
    const rows = (nodes.get(id) ?? []).map(n => {
      const model = iconKind(n);
      const mark = n.change ? { removed: '−', added: '+', moved: '↔' }[n.change] : '';
      return `<button data-go="${esc(n.key)}" title="${esc(n.title)}" style="--c:${theme.node[model] ?? theme.fallback}">` +
        `${glyph(model)}<span>${esc(n.title)}</span>${mark}</button>`;
    });
    return boxes.join('') + rows.join('');
  }
  tree.innerHTML = `<h3>${t().explorer}</h3>${branch('')}`;
}

function highlightExplorer() {
  const tree = $('explorer');
  tree.querySelector('[aria-current]')?.removeAttribute('aria-current');
  const key = st.selected || st.focus;
  if (!key) return;
  const row = tree.querySelector<HTMLElement>(`[data-go="${CSS.escape(key)}"]`);
  if (!row) return;
  row.setAttribute('aria-current', 'true');
  for (let parent = row.closest('details'); parent; parent = parent.parentElement?.closest('details') ?? null) {
    parent.open = true;
  }
  if (!$('spaces').classList.contains('closed')) row.scrollIntoView({ block: 'nearest' });
}

$('explorer').addEventListener('click', ev => {
  const key = (ev.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
  if (!key) return;
  ev.preventDefault();
  if (boxById(key)) goTo(key, key);
  else select(key);
});

function tool(id: string, icon: string, label: string, text = false) {
  const button = $(id);
  button.innerHTML = glyph(icon) + (text ? esc(label) : '');
  button.title = label;
  button.setAttribute('aria-label', label);
}

function renderTools() {
  const sc = scene(), tr = t();
  const count = sc.nodes.filter(n => !n.hidden && n.change !== 'removed').length;
  $('summary').innerHTML = glyph('vpc') + tr.statResources(count) + glyph('link') + tr.statConnections(sc.edges.length);
  $('empty').hidden = !ed.on || !!sc.boxes.length || !!count;
  $('empty').textContent = tr.startMap;
  tool('overview', 'cluster', tr.mapView, true);
  tool('compare', 'compare', tr.compare, true);
  const dns = $('dnsLayer');
  dns.hidden = !fullScene().nodes.some(n => n.kind === 'dns_record');
  dns.title = tr.dnsLayer;
  dns.setAttribute('aria-label', tr.dnsLayer);
  dns.setAttribute('aria-pressed', String(showDNS));
  dns.textContent = 'DNS';
  tool('inspector', 'panel', tr.inspector);
  tool('fit', 'fit', tr.fit);
  tool('plus', 'plus', tr.zoomIn);
  tool('minus', 'minus', tr.zoomOut);
  $('help').title = tr.shortcuts;
  $('inspector').setAttribute('aria-expanded', String(!$('panel').hidden));
  $('compare').hidden = !comparison();
  $('compare').setAttribute('aria-pressed', String(!!sc.compared || !!targetOf()));
  $('overview').setAttribute('aria-pressed', String(!sc.compared && !targetOf()));
  quality.refresh();
}

function comparison() {
  if (scene().compared || targetOf()) return st.sceneName;
  const space = st.doc?.spaces?.find(s => s.compared);
  return space ? SPACE + space.name : st.doc?.targets[0]?.name;
}

function showPanel(show: boolean) {
  $('panel').hidden = !show;
  $('inspector').setAttribute('aria-expanded', String(show));
}
$('dnsLayer').onclick = () => {
  showDNS = !showDNS;
  if (!showDNS && nodeByKey(st.selected)?.kind === 'dns_record') st.selected = '';
  setScene(st.sceneName);
  if (nodeByKey(st.selected)) flyToSelection(st.selected, true);
};
$('inspector').onclick = () => showPanel(!!$('panel').hidden);
$('overview').onclick = () => {
  if (!st.doc) return;
  if (scene().compared || targetOf()) setScene(CURRENT);
  goTo('');
};
$('compare').onclick = () => {
  if (!st.doc) return;
  const name = comparison();
  if (name && name !== st.sceneName) setScene(name);
  goTo('');
};
$('help').onclick = () => {
  $('hint').hidden = !$('hint').hidden;
  $('help').setAttribute('aria-expanded', String(!$('hint').hidden));
};
$('fit').onclick = () => { if (st.doc) fly(st.focus, true); };
for (const id of ['plus', 'minus']) {
  $(id).onclick = () => {
    userMoved = true;
    cancelAnimationFrame(flight);
    camera.zoom = THREE.MathUtils.clamp(camera.zoom * (id === 'plus' ? 1.2 : 1 / 1.2), controls.minZoom, controls.maxZoom);
    camera.updateProjectionMatrix();
    requestRender();
  };
}

function renderScenes() {
  renderExplorer(scene());
  renderTools();
  highlightExplorer();
  const doc = st.doc!;
  const tr = t();
  const collapsed = localStorage.getItem(SIDEBAR_KEY) === 'closed';
  $('spaces').classList.toggle('closed', collapsed);
  $('spacestitle').textContent = tr.spacesTitle;
  const toggle = $<HTMLButtonElement>('spacestoggle');
  toggle.innerHTML = glyph('panel');
  toggle.setAttribute('aria-expanded', String(!collapsed));
  toggle.title = collapsed ? tr.spacesOpen : tr.spacesClose;
  toggle.setAttribute('aria-label', toggle.title);
  if (imported) {
    $('spacelist').innerHTML = sceneRow(CURRENT, doc.title, ICON_MAP, tr.snapshot);
    $('spacefoot').innerHTML = '';
    return;
  }
  const rows = [sceneRow(CURRENT, tr.currentMap, ICON_MAP, esc(tr.currentMeta))];
  for (const s of doc.spaces ?? []) {
    let meta = esc(tr.spaceBlank);
    if (s.compared) {
      const c = counts(s);
      meta = c.added + c.removed + c.moved === 0 ? esc(tr.noChanges)
        : `<i class="a">+${c.added}</i> <i class="r">−${c.removed}</i> <i class="m">↔${c.moved}</i>`;
    }
    rows.push(sceneRow(SPACE + s.name, s.title || s.name, ICON_SPACE, meta));
  }
  if (!doc.spaces?.length) rows.push(`<p class="sp-empty">${esc(ed.on ? tr.spacesEmptyEdit : tr.spacesEmpty)}</p>`);
  if (doc.targets.length) {
    rows.push(`<p class="sp-group">${esc(tr.oldTargets)}</p>`);
    for (const s of doc.targets) rows.push(sceneRow(s.name, s.title || s.name, ICON_PLAN, esc(tr.oldTargetMeta)));
  }
  $('spacelist').innerHTML = rows.join('');
  $('spacefoot').innerHTML = ed.on ? `<button class="sp-new" data-newplan>${esc(tr.newSpace)}</button>`
    : doc.editable ? '' : `<p class="sp-hint">${esc(tr.spacesHint)}</p>`;
}
for (const id of ['spacelist', 'spacefoot']) {
  $(id).addEventListener('click', ev => {
    const el = ev.target as HTMLElement;
    if (el.closest('[data-newplan]')) { openNewPlan(el.getBoundingClientRect()); return; }
    const b = el.closest<HTMLElement>('[data-scene]');
    if (b) setScene(b.dataset.scene ?? CURRENT);
  });
}
$('spacestoggle').addEventListener('click', () => {
  const closed = $('spaces').classList.contains('closed');
  localStorage.setItem(SIDEBAR_KEY, closed ? 'open' : 'closed');
  renderScenes();
});

function setScene(name: string) {
  clearSearch();
  closePicker();
  showPanel(true);
  st.sceneName = name;
  if (st.focus && !boxById(st.focus)) st.focus = '';
  if (st.selected && !infoOf(st.selected)) st.selected = '';
  renderScenes();
  renderErrors();
  build();
  fly(st.focus, true);
  renderPanel();
  renderCrumbs();
  syncHash();
}

const search = $<HTMLInputElement>('search');
const results = $<HTMLUListElement>('results');
let activeHit = -1;
search.addEventListener('input', () => {
  if (!st.doc) return;
  st.query = search.value.trim();
  applyFocus();
  if (!st.query) { clearSearch(false); return; }
  const sc = fullScene();
  const infos: Info[] = [...sc.nodes, ...sc.boxes.flatMap(b => (b.info ? [b.info] : []))];
  const hits = infos.filter(i => matches(i, st.query)).slice(0, 12);
  results.innerHTML = hits.map((h, i) => `<li role="option" id="hit-${i}" data-go="${esc(h.key)}">${esc(h.title)}<small>${esc(t().kind[h.kind] ?? h.kind)}</small></li>`).join('');
  if (!hits.length) results.innerHTML = `<li role="status">${t().noHits}</li>`;
  activeHit = -1;
  search.removeAttribute('aria-activedescendant');
  search.setAttribute('aria-expanded', 'true');
  results.hidden = false;
});
// clearSearch empties the search box; the picked result stays selected.
function clearSearch(blur = true) {
  results.replaceChildren();
  search.removeAttribute('aria-activedescendant');
  search.setAttribute('aria-expanded', 'false');
  search.value = '';
  st.query = '';
  results.hidden = true;
  if (blur) search.blur();
}

document.addEventListener('pointerdown', ev => {
  if (!results.hidden && !(ev.target as Element).closest('.search')) {
    clearSearch();
    applyFocus();
  }
});
results.addEventListener('click', ev => {
  const key = (ev.target as HTMLElement).closest<HTMLElement>('[data-go]')?.dataset.go;
  if (!key) return;
  clearSearch();
  if (nodeByKey(key)) select(key); else goTo(key, key);
});
search.addEventListener('keydown', ev => {
  if (ev.key === 'Escape') { clearSearch(); applyFocus(); }
  if (ev.key === 'Tab') { clearSearch(false); applyFocus(); }
  const rows = results.querySelectorAll<HTMLElement>('[data-go]');
  if (!rows.length) return;
  if (ev.key === 'Enter') rows[Math.max(0, activeHit)].click();
  if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp') return;
  ev.preventDefault();
  if (activeHit >= 0) rows[activeHit].setAttribute('aria-selected', 'false');
  if (activeHit < 0) activeHit = ev.key === 'ArrowDown' ? 0 : rows.length - 1;
  else activeHit = (activeHit + (ev.key === 'ArrowDown' ? 1 : -1) + rows.length) % rows.length;
  rows[activeHit].setAttribute('aria-selected', 'true');
  rows[activeHit].scrollIntoView({ block: 'nearest' });
  search.setAttribute('aria-activedescendant', rows[activeHit].id);
});

$('lang').addEventListener('click', () => { toggleLang(); renderChrome(); build(); renderPanel(); });
$('theme').addEventListener('click', () => {
  theme = theme.name === 'light' ? DARK : LIGHT;
  saveTheme(theme);
  applyTheme();
  renderChrome();
  build();
});

// Icons for the theme button: the theme a click switches to.
const ICON_MOON = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"/></svg>';
const ICON_SUN = '<svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.8 1.8M4.9 19.1l1.8-1.8M17.3 6.7l1.8-1.8" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>';

$('exportMap').onclick = () => {
  if (!st.doc) return;
  showExport(st.doc, fullScene(), () => captureMap(renderer, $('labels'), () => {
    renderer.render(world3, camera);
    labelRenderer.render(world3, camera);
    declutter();
  }));
};
$('importMap').onclick = () => {
  if (busy) { toast(t().waitForSave, false, false); return; }
  showImport(doc => {
    events?.close();
    cancelDrag();
    cancelConnect();
    closePicker();
    $('toast').hidden = true;
    ed.on = false;
    imported = true;
    st.doc = doc;
    st.sceneName = CURRENT;
    st.selected = st.focus = '';
    showDNS = false;
    hiddenKinds.clear();
    hiddenKinds.add('network_allow');
    clearSearch();
    showPanel(true);
    document.title = doc.title + ' · infrawalk';
    $('title').textContent = doc.title;
    panelKey = '';
    renderChrome();
    build();
    fly('', true);
    renderPanel();
  });
};
$('restore').onclick = () => location.reload();
$('github').onclick = () => {
  if (busy) { toast(t().waitForSave, false, false); return; }
  if (st.doc) openGitHub(st.doc);
};
$('ai').onclick = () => showAI(st.doc?.mcp, !!st.doc?.editable);

// Map quality covers doc.current only; the button is hidden for targets, work spaces and imported files.
const quality = initQuality({
  doc: () => st.doc!,
  available: () => !!st.doc && !imported && st.sceneName === CURRENT,
  go: key => select(key),
  beforeOpen: () => {
    $('changedlist').hidden = true;
    if (!results.hidden) { clearSearch(); applyFocus(); }
  },
});

function renderChrome() {
  const tr = t();
  $('lang').textContent = tr.language;
  for (const [id, icon, title] of [['importMap', 'upload', tr.importMap], ['exportMap', 'download', tr.exportMap], ['github', 'branch', 'GitHub'], ['ai', 'spark', 'AI']]) {
    const button = $<HTMLButtonElement>(id);
    button.innerHTML = glyph(icon, 16) + '<span>' + title + '</span>';
    button.title = title;
    button.setAttribute('aria-label', title);
    button.disabled = showroom || !st.doc;
  }
  $('repoCopy').hidden = imported || !githubCopy();
  $('repoCopy').querySelector('span')!.textContent = 'GitHub · ' + (st.doc?.mcp?.directory ?? '');
  $('repoCopy').querySelector('a')!.textContent = tr.restore;
  $('snapshot').hidden = !imported;
  $('snapshot').querySelector('span')!.textContent = tr.snapshot;
  $('restore').textContent = tr.restore;
  const themeLabel = theme.name === 'light' ? tr.themeDark : tr.themeLight;
  $('theme').innerHTML = theme.name === 'light' ? ICON_MOON : ICON_SUN;
  $('theme').title = themeLabel;
  $('theme').setAttribute('aria-label', themeLabel);
  $('glass').innerHTML = glyph('search');
  search.setAttribute('aria-label', tr.search);
  search.placeholder = tr.search;
  search.title = tr.searchHint;
  $('hint').textContent = tr.keys;
  $('loadingtext').textContent = tr.loading;
  renderEditBar();
  renderCrumbs();
  if (st.doc) { renderScenes(); renderErrors(); }
  quality.refresh();
}

function renderErrors() {
  const doc = st.doc!;
  const el = $('errors');
  const tr = t();
  if (imported) {
    el.textContent = doc.warnings ? tr.incomplete : '';
    el.hidden = !doc.warnings;
    el.classList.add('warn');
    return;
  }
  const parts: string[] = [];
  const gaps = spaceOf() ? [] : (doc.gaps ?? []);
  if (doc.errors.length) parts.push(`${tr.errors}${doc.errors.map(e => `<code>${esc(e)}</code>`).join('')}`);
  const own = spaceOf() ? scene().errors ?? [] : [];
  if (own.length) parts.push(`${tr.errors}${own.map(e => `<code>${esc(e)}</code>`).join('')}`);
  if (gaps.length) {
    const items = gaps.map(g => `<li>${g.account ? link(g.account, `${g.type} “${g.source}”`) : esc(`${g.type} “${g.source}”`)}: ${esc(g.skipped.join(' · '))}</li>`);
    parts.push(`<b>⚠ ${esc(tr.gapsBanner)}</b><ul>${items.join('')}</ul>`);
  } else if (!spaceOf() && !doc.errors.length && doc.warnings) parts.push(esc(tr.warnings(doc.warnings)));
  el.innerHTML = parts.join('');
  el.hidden = parts.length === 0;
  el.classList.toggle('warn', !doc.errors.length);
}

document.addEventListener('keydown', ev => {
  if (!st.doc || $('transfer').hasAttribute('open') || $('qualityDialog').hasAttribute('open') || $('choose').hasAttribute('open') || ev.target === search || typing(ev.target)) return;
  if ((ev.metaKey || ev.ctrlKey) && (ev.key === 'z' || ev.key === 'Z') && !ev.shiftKey) {
    if (ed.on) { ev.preventDefault(); void edit({ op: 'undo' }); }
    return;
  }
  if (ev.metaKey || ev.ctrlKey || ev.altKey) return;
  if ((ev.key === 'e' || ev.key === 'E') && st.doc?.editable) { toggleEdit(); return; }
  if (ev.key === 'Escape' && (dragging || connecting || !$('connectpick').hidden)) { cancelDrag(); cancelConnect(); closePicker(); suppressClick = false; return; }
  if (ev.key === '/') { ev.preventDefault(); search.focus(); }
  else if (ev.key === 'Escape' && st.query) { ev.preventDefault(); clearSearch(); applyFocus(); }
  else if (ev.key === 'Escape' || ev.key === 'Backspace') { ev.preventDefault(); up(); }
  else if (ev.key === 't' || ev.key === 'T') {
    const names = [CURRENT, ...(st.doc?.spaces ?? []).map(s => SPACE + s.name), ...(st.doc?.targets.map(s => s.name) ?? [])];
    setScene(names[(names.indexOf(st.sceneName) + 1) % names.length]);
  }
});

// ── address: #scene=…&box=…&sel=… ───────────────────────────────────────────
function syncHash() {
  if (imported) return;
  const p = new URLSearchParams();
  if (spaceOf()) p.set('space', spaceOf());
  else if (st.sceneName !== CURRENT) p.set('scene', st.sceneName);
  if (st.focus) p.set('box', st.focus);
  if (st.selected) p.set('sel', st.selected);
  const next = p.toString();
  if (location.hash.slice(1) !== next) history.replaceState(null, '', next ? `#${next}` : location.pathname);
}

function readHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  const sp = p.get('space');
  st.sceneName = sp ? SPACE + sp : p.get('scene') ?? CURRENT;
  st.focus = p.get('box') ?? '';
  st.selected = p.get('sel') ?? '';
  if (nodeByKey(st.selected)?.kind === 'dns_record') showDNS = true;
  if (!st.focus && boxById(st.selected)?.kind === 'subnet') st.focus = st.selected;
}

// A pasted link or the back button changes only the hash.
window.addEventListener('hashchange', () => {
  if (imported) { location.reload(); return; }
  // The edit address pasted into an open tab: take the token and read again.
  if (!showroom && new URLSearchParams(location.hash.slice(1)).has('token')) { takeToken(); listen(); void load(true); return; }
  if (!st.doc) return;
  const before = st.sceneName;
  const hadDNS = showDNS;
  readHash();
  if (st.sceneName !== before || hadDNS !== showDNS) { setScene(st.sceneName); return; }
  if (st.focus && !boxById(st.focus)) st.focus = '';
  fly(st.focus);
  applyFocus();
  renderPanel();
  renderCrumbs();
});

// ── loading ─────────────────────────────────────────────────────────────────
async function load(first: boolean) {
  const res = await fetch(API_SCENE, { cache: 'no-store', headers: readHeaders() });
  if (imported) return;
  if (res.status === 403) {
    const el = $('errors');
    // No token, or one from an earlier run of serve --edit.
    el.textContent = t().noToken;
    $('loading').hidden = true;
    el.hidden = false;
    return;
  }
  const doc = (await res.json()) as Document;
  if (imported) return;
  st.doc = doc;
  $('loading').hidden = true;
  ed.version = st.doc.version ?? '';
  if (!st.doc.editable) ed.on = false;
  document.title = `${st.doc.title} · infrawalk`;
  $('title').textContent = st.doc.title;
  if (showroom) {
    st.doc.editable = false;
    const { startTour } = await import('./tour');
    startTour(step => {
      if (step === 'compare') {
        $('compare').click();
      } else {
        if (st.sceneName !== CURRENT) setScene(CURRENT);
        select(step);
      }
      if (matchMedia('(max-width: 850px)').matches && step !== 'service.api') {
        const section = $('panel').querySelector<HTMLElement>(step === 'compare' ? 'section.plan' : 'section.ps');
        if (section) $('panel').scrollTop = section.offsetTop;
      }
    });
  }
  if (first) readHash();
  if (showroom && !location.hash) st.selected = 'service.api';
  const known = spaceOf() ? (st.doc.spaces ?? []).some(s => s.name === spaceOf()) : st.doc.targets.some(s => s.name === st.sceneName);
  if (st.sceneName !== CURRENT && !known) st.sceneName = CURRENT;
  if (st.focus && !boxById(st.focus)) st.focus = '';
  if (st.selected && !infoOf(st.selected)) st.selected = '';
  renderChrome();
  build();
  if (first) fly(st.focus, true);
  if (first && nodeObjs.has(st.selected)) flyToSelection(st.selected, true);
  if (showroom) document.getElementById('demo-fallback')?.remove();
  renderPanel();
}

renderChrome();
void load(true);
// The page reloads when files change. A token taken later needs a new stream.
let events: EventSource | null = null;
function listen() {
  if (showroom) return;
  events?.close();
  events = new EventSource(eventsURL(API_EVENTS));
  events.addEventListener('change', () => { void load(false); });
}
listen();

// ── edit mode ───────────────────────────────────────────────────────────────
function toggleEdit() {
  if (!st.doc?.editable) return;
  ed.on = !ed.on;
  if (!ed.on) { cancelDrag(); cancelConnect(); closePicker(); }
  else if (nodeObjs.has(st.selected)) fly(st.focus, true);
  renderEditBar();
  if (st.doc) renderScenes();
  applyFocus();
  renderPanel();
}

function renderEditBar() {
  const tr = t();
  $('worldView').hidden = imported || ed.on || !st.doc;
  const btn = $<HTMLButtonElement>('editbtn');
  const editable = !!st.doc?.editable;
  btn.hidden = !editable;
  btn.innerHTML = glyph(ed.on ? 'check' : 'edit', 16) + (ed.on ? tr.editDone : tr.edit);
  btn.setAttribute('aria-pressed', String(ed.on));
  document.body.classList.toggle('editing', ed.on);
  const info = $('editinfo');
  info.hidden = !ed.on;
  info.textContent = tr.editing;
  const changed = $<HTMLButtonElement>('changed');
  changed.hidden = !editable || ed.changed.length === 0;
  changed.textContent = tr.changedFiles(ed.changed.length);
  const list = $('changedlist');
  list.innerHTML = `<ul>${ed.changed.map(f => `<li><code>${esc(f)}</code></li>`).join('')}</ul><p>${esc(tr.changedHint)}</p>`;
  if (changed.hidden) list.hidden = true;
  renderPalette();
}

$('worldView').onclick = () => {
  if (busy || imported || ed.on || !st.doc) return;
  syncHash();
  location.assign('./world/' + location.hash);
};

$('editbtn').addEventListener('click', toggleEdit);
$('changed').addEventListener('click', () => { $('changedlist').hidden = !$('changedlist').hidden; });

let toastTimer = 0;
function toast(text: string, bad: boolean, canUndo: boolean) {
  const el = $('toast');
  const tr = t();
  el.innerHTML = `<span>${esc(text)}</span>${canUndo ? `<button type="button" data-undo>${esc(tr.undo)} <kbd>⌘Z</kbd></button>` : ''}`;
  el.classList.toggle('bad', bad);
  el.hidden = false;
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => { el.hidden = true; }, bad ? 9000 : 5000);
}
$('toast').addEventListener('click', ev => {
  if ((ev.target as HTMLElement).closest('[data-undo]')) void edit({ op: 'undo' });
});

// Edits that name a resource only sync knew give it a new key.
const NAMING: Set<string> = new Set(['title', 'system', 'place']);

let busy = false;
async function edit(op: EditOp): Promise<EditReply | null> {
  if (busy || !st.doc?.editable) return null;
  busy = true;
  const tr = t();
  let reply: EditReply;
  // Edits in a work space go to its folder; new_space names none.
  if (op.space === undefined && op.op !== 'new_space' && op.op !== 'undo') op.space = spaceOf();
  try {
    reply = await send(op, ed.version);
  } catch (err) {
    busy = false;
    toast(`${tr.notSaved}: ${String(err)}`, true, false);
    return null;
  }
  busy = false;
  if (reply.version) ed.version = reply.version;
  if (!reply.ok) {
    if (reply.status === 409 && op.op !== 'undo') {
      await load(false);
      toast(tr.staleReloaded, true, false);
    } else toast(`${tr.notSaved}: ${reply.message}`, true, false);
    return null;
  }
  ed.changed = reply.changed;
  ed.undo = reply.undo;
  if (op.key && NAMING.has(op.op) && st.selected === op.key) st.selected = renamedKey(op.key, reply.message);
  renderEditBar();
  const spaceDone: Record<string, string> = { new_space: tr.spaceCreated, space_title: tr.spaceRenamed, delete_space: tr.spaceDeleted };
  toast(op.op === 'undo' ? tr.undone : spaceDone[op.op] ?? (reply.file ? tr.saved(reply.file) : reply.message), false, reply.undo > 0);
  await load(false);
  // A new plan or space opens right away; a deleted space goes back to the current map.
  const plan = op.op === 'new_target' ? /^created target (\S+) in /.exec(reply.message)?.[1] : undefined;
  if (plan && st.doc?.targets.some(s => s.name === plan)) setScene(plan);
  if ((op.op === 'add' || op.op === 'plan_add') && op.kind === 'dns_record' && !showDNS) {
    showDNS = true;
    setScene(st.sceneName);
  }
  const made = op.op === 'new_space' ? /^created space (\S+)$/.exec(reply.message)?.[1] : undefined;
  if (made && st.doc?.spaces?.some(s => s.name === made)) setScene(SPACE + made);
  if (op.op === 'delete_space' && spaceOf()) setScene(CURRENT);
  syncHash();
  return reply;
}

// Panel controls name their edit in data-edit.
$('panel').addEventListener('change', ev => {
  const el = ev.target as HTMLInputElement | HTMLSelectElement;
  const kind = el.dataset.edit;
  const key = st.selected;
  if (ed.on && kind === 'space_title' && spaceOf()) {
    const title = el.value.trim();
    if (title && title !== scene().title) void edit({ op: 'space_title', space: spaceOf(), title });
    return;
  }
  if (!ed.on || !key) return;
  if (kind === 'title') {
    const title = el.value.trim();
    if (title && title !== infoOf(key)?.title) void edit({ op: 'title', key, title });
  } else if (kind === 'system') {
    void edit({ op: 'system', key, system: el.value });
  }
});

$('panel').addEventListener('click', ev => {
  const el = (ev.target as HTMLElement).closest<HTMLElement>('[data-edit]');
  if (!el || !ed.on || el.tagName !== 'BUTTON') return;
  const plan = targetOf();
  const tr = t();
  switch (el.dataset.edit) {
    case 'to_space':
      if (plan) void edit({ op: 'new_space', title: scene().title || plan, from: `target:${plan}` });
      return;
    case 'delete_space':
      if (spaceOf() && confirm(tr.deleteSpaceConfirm(scene().title || spaceOf()))) void edit({ op: 'delete_space', space: spaceOf() });
      return;
    case 'add': {
      const form = el.closest<HTMLElement>('.addform');
      const title = form?.querySelector<HTMLInputElement>('.add-title')?.value.trim() ?? '';
      const kind = form?.querySelector<HTMLSelectElement>('.add-kind')?.value ?? '';
      if (title && kind) void edit({ op: 'add', kind, title, in: form?.dataset.in ?? '' });
      return;
    }
    case 'remove_resource':
      if (st.selected && confirm(tr.removeResourceConfirm(titleOf(st.selected)))) void edit({ op: 'remove_resource', key: st.selected });
      return;
  }
  if (plan && el.dataset.edit === 'plan_undo') { void edit({ op: 'plan_undo', target: plan, key: el.dataset.key ?? '' }); return; }
  if (plan && el.dataset.edit === 'plan_add') {
    const form = el.closest<HTMLElement>('.addform');
    const title = form?.querySelector<HTMLInputElement>('.add-title')?.value.trim() ?? '';
    const kind = form?.querySelector<HTMLSelectElement>('.add-kind')?.value ?? '';
    if (title && kind) void edit({ op: 'plan_add', target: plan, kind, title, in: form?.dataset.in ?? '' });
    return;
  }
  const key = st.selected;
  if (!key) return;
  if (plan && el.dataset.edit === 'plan_remove') { void edit({ op: 'plan_remove', target: plan, key }); return; }
  switch (el.dataset.edit) {
    case 'unplace': void edit({ op: 'unplace', key }); break;
    case 'remove_note': void edit({ op: 'remove_note', name: el.dataset.name ?? '' }); break;
    case 'remove_connection': void edit({ op: 'remove_connection', name: el.dataset.name ?? '' }); break;
    case 'note': {
      const text = $('panel').querySelector<HTMLTextAreaElement>('.ed-note')?.value.trim() ?? '';
      if (text) void edit({ op: 'note', key, text });
      break;
    }
  }
});

$('panel').addEventListener('keydown', ev => {
  const el = ev.target as HTMLElement;
  // Enter saves a name and leaves the field, so the next keys are shortcuts again.
  if (ev.key === 'Enter' && el.tagName === 'INPUT' && el.dataset.edit) { (el as HTMLInputElement).blur(); return; }
  if (el.classList.contains('ed-title') && ev.key === 'Escape') {
    (el as HTMLInputElement).value = infoOf(st.selected)?.title ?? '';
    el.blur();
  }
});

// ── drag onto a box: move a resource, or make one from the palette ─────────
// In edit mode a resource can be dragged by its icon or its label; a kind can
// be dragged out of the palette (docs/EDIT.md 18). While dragging, boxes that
// can hold the kind glow and the box it would land in is marked: the box under
// the pointer, or the nearest box above it that can hold the kind, or no box
// at all for kinds that need none. Boxes infrawalk makes up (account-wide) never hold anything themselves.
const PALETTE_KINDS = ['account', 'vpc', 'cluster', 'service', 'website', 'function', 'database', 'cache', 'queue', 'bucket', 'load_balancer', 'external'];
interface Drag {
  mode: 'move' | 'create';
  kind: string;
  key: string; // the resource moved ('' when creating)
  from: THREE.Vector3;
  started: boolean;
  target: string;
  ok: boolean;
  x: number;
  y: number;
}
let dragging: Drag | null = null;
let suppressClick = false;
const dragPlane = new THREE.Plane();
const dragPoint = new THREE.Vector3();

function realBox(id: string): string {
  for (const a of [...ancestors(id)].reverse()) if (boxById(a)?.info) return a;
  return '';
}

// homeOf is the real box a resource or box sits in now.
function homeOf(key: string): string {
  const n = nodeByKey(key);
  if (n) return realBox(n.box);
  const parent = boxById(key)?.parent;
  return parent ? realBox(parent) : '';
}

function allowedIn(boxKind: string, kind: string): boolean {
  return st.doc?.placement?.[boxKind]?.includes(kind) ?? false;
}

// dropFor finds where kind lands when let go over box (deepest under the pointer).
function dropFor(kind: string, box: string, moving = ''): { id: string; ok: boolean } {
  const chain = [...ancestors(box)].reverse();
  // A box cannot be put into itself or into a box inside it.
  if (moving && chain.includes(moving)) return { id: '', ok: false };
  for (const id of chain) {
    const b = boxById(id);
    if (b?.info && b.info.change !== 'removed' && allowedIn(b.info.kind, kind)) return { id, ok: true };
  }
  return { id: '', ok: allowedIn('', kind) };
}

function kindName(kind: string): string { return t().kind[kind] ?? kind; }

// hintFor says, next to the pointer, what letting go would do.
function hintFor(d: Drag): string {
  const tr = t();
  if (!d.ok) {
    const homes = Object.keys(st.doc?.placement ?? {}).filter(k => k && allowedIn(k, d.kind)).map(kindName);
    return tr.cannotPlace(kindName(d.kind), homes.join(', '));
  }
  if (d.mode === 'move' && d.target === homeOf(d.key)) return tr.sameBox;
  return d.target ? tr.dropInto(titleOf(d.target)) : tr.dropTop;
}

function markHomes(kind: string, on: boolean) {
  for (const o of boxObjs.values()) {
    const k = o.box.info?.kind;
    o.label.classList.toggle('can-drop', on && !!k && o.box.info?.change !== 'removed' && allowedIn(k, kind));
  }
}

function setDropTarget(id: string) {
  if (!dragging) return;
  for (const o of boxObjs.values()) o.label.classList.toggle('drop', o.box.id === id && id !== '');
  dragging.target = id;
}

function showDragUI(ev: PointerEvent) {
  if (!dragging) return;
  const hint = $('draghint');
  hint.textContent = hintFor(dragging);
  hint.classList.toggle('bad', !dragging.ok);
  hint.hidden = false;
  hint.style.left = `${ev.clientX + 16}px`;
  hint.style.top = `${ev.clientY + 18}px`;
  const ghost = $('dragghost');
  if (dragging.mode === 'create' || boxById(dragging.key)) {
    const name = dragging.mode === 'create' ? kindName(dragging.kind) : titleOf(dragging.key);
    ghost.innerHTML = `<i style="background:${esc(theme.node[dragging.kind] ?? theme.fallback)}"></i>${esc(name)}`;
    ghost.hidden = false;
    ghost.style.left = `${ev.clientX}px`;
    ghost.style.top = `${ev.clientY}px`;
  }
}

function cancelDrag() {
  if (!dragging) return;
  const o = dragging.key ? nodeObjs.get(dragging.key) : undefined;
  if (o) o.group.position.copy(dragging.from);
  setDropTarget('');
  markHomes(dragging.kind, false);
  dragging = null;
  $('draghint').hidden = true;
  $('dragghost').hidden = true;
  controls.enabled = true;
  renderer.domElement.style.cursor = '';
  document.body.classList.remove('dragging');
  labelsDirty = true;
  requestRender();
}

function startDrag(d: Omit<Drag, 'started' | 'target' | 'ok'>) {
  dragging = { ...d, started: false, target: '', ok: false };
  controls.enabled = false;
}

// Listen on the window in the capture phase, before OrbitControls (or a
// label's own handler) sees the press.
window.addEventListener('pointerdown', ev => {
  if (!ed.on || ev.button !== 0) return;
  const el = ev.target as HTMLElement;
  const item = el.closest<HTMLElement>('#palette [data-kind]');
  if (item) {
    ev.preventDefault();
    startDrag({ mode: 'create', kind: item.dataset.kind ?? '', key: '', from: new THREE.Vector3(), x: ev.clientX, y: ev.clientY });
    return;
  }
  // A box (VPC, cluster …) moves by its label; it does not follow the
  // pointer in 3D, a tag does.
  const boxLabel = el.closest<HTMLElement>('#labels .bl[data-box]');
  const box = boxLabel ? boxById(boxLabel.dataset.box ?? '') : undefined;
  if (box?.info && box.info.change !== 'removed') {
    startDrag({ mode: 'move', kind: box.info.kind, key: box.id, from: new THREE.Vector3(), x: ev.clientX, y: ev.clientY });
    return;
  }
  let key = '';
  if (el === renderer.domElement) key = pick(ev).node ?? '';
  else key = el.closest<HTMLElement>('#labels .nl[data-key]')?.dataset.key ?? '';
  const o = key && !key.startsWith(GHOST) ? nodeObjs.get(key) : undefined;
  if (!o) return;
  startDrag({ mode: 'move', kind: o.node.kind, key, from: o.group.position.clone(), x: ev.clientX, y: ev.clientY });
}, true);

window.addEventListener('pointermove', ev => {
  if (!dragging) return;
  if (!dragging.started && Math.hypot(ev.clientX - dragging.x, ev.clientY - dragging.y) < 6) return;
  if (!dragging.started) {
    dragging.started = true;
    markHomes(dragging.kind, true);
    document.body.classList.add('dragging');
  }
  renderer.domElement.style.cursor = 'grabbing';
  const r = renderer.domElement.getBoundingClientRect();
  pointer.set(((ev.clientX - r.left) / r.width) * 2 - 1, -((ev.clientY - r.top) / r.height) * 2 + 1);
  ray.setFromCamera(pointer, camera);
  const o = dragging.key ? nodeObjs.get(dragging.key) : undefined;
  if (o) {
    dragPlane.set(new THREE.Vector3(0, 1, 0), -dragging.from.y);
    if (ray.ray.intersectPlane(dragPlane, dragPoint)) o.group.position.set(dragPoint.x, dragging.from.y + 0.6, dragPoint.z);
  }
  const over = ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom;
  let deepest = '', depth = -1;
  if (over) {
    for (const h of ray.intersectObjects(pickables, false)) {
      const box = h.object.userData.box as string | undefined;
      if (box && (lay.depth.get(box) ?? 0) > depth) { deepest = box; depth = lay.depth.get(box) ?? 0; }
    }
  }
  const label = document.elementFromPoint(ev.clientX, ev.clientY)?.closest<HTMLElement>('.bl[data-box]');
  if (label?.dataset.box) deepest = label.dataset.box;
  const drop = over ? dropFor(dragging.kind, deepest, boxById(dragging.key) ? dragging.key : '') : { id: '', ok: false };
  dragging.ok = drop.ok;
  setDropTarget(drop.ok ? drop.id : '');
  showDragUI(ev);
  labelsDirty = true;
  requestRender();
});

window.addEventListener('pointerup', () => {
  if (!dragging) return;
  // Copy before cancelDrag clears the target on the shared object.
  const d = { ...dragging };
  cancelDrag();
  if (!d.started) return;
  // The click that ends a drag must not also select or walk into a box.
  downAt = null;
  suppressClick = true;
  setTimeout(() => { suppressClick = false; }, 0);
  if (!d.ok) return;
  if (d.mode === 'move') {
    if (d.target === homeOf(d.key)) return;
    if (targetOf()) void edit({ op: 'move', target: targetOf(), key: d.key, in: d.target });
    else void edit({ op: 'place', key: d.key, in: d.target });
    return;
  }
  void createAt(d.kind, d.target);
}, true);

window.addEventListener('click', ev => {
  if (suppressClick) { ev.stopPropagation(); ev.preventDefault(); suppressClick = false; }
}, true);

// createAt makes a new resource of kind in box, selects it and puts the
// cursor in its name field.
async function createAt(kind: string, box: string) {
  const title = t().newOf(kindName(kind));
  const reply = targetOf()
    ? await edit({ op: 'plan_add', target: targetOf(), kind, title, in: box })
    : await edit({ op: 'add', kind, title, in: box });
  const name = reply ? /^created (\S+) (\S+) in /.exec(reply.message) : null;
  if (!name) return;
  const key = `${name[1]}.${name[2]}`;
  if (boxById(key)) goTo(key, key);
  else if (nodeByKey(key)) {
    select(key);
    fly(st.focus, true);
  }
  const field = $('panel').querySelector<HTMLInputElement>('.ed-title');
  if (field) { field.focus(); field.select(); }
}

// Keyboard and click alternatives share the drag handlers' validation and writes.
function chooseDestination(title: string, options: [string, string][], submit: (id: string) => void) {
  const dialog = $<HTMLDialogElement>('choose');
  dialog.innerHTML = `<form method="dialog"><strong>${esc(title)}</strong><label>${t().choose}
    <select autofocus>${options.map(([id, label]) => `<option value="${esc(id)}">${esc(label)}</option>`).join('')}</select>
    </label><div><button value="cancel">${t().cancel}</button><button class="btn primary" value="ok">${esc(title)}</button></div></form>`;
  dialog.returnValue = '';
  dialog.onclose = () => {
    if (dialog.returnValue === 'ok' && ed.on) submit(dialog.querySelector('select')!.value);
  };
  dialog.showModal();
}

$('palette').onclick = ev => {
  if (!ed.on) return;
  const button = (ev.target as Element).closest('button');
  if (button?.hasAttribute('data-undo')) { void edit({ op: 'undo' }); return; }
  const kind = button?.dataset.kind;
  if (!kind) return;
  const homes: [string, string][] = [];
  if (allowedIn('', kind)) homes.push(['', t().dropTop]);
  for (const b of scene().boxes) {
    if (b.info && b.info.change !== 'removed' && allowedIn(b.info.kind, kind)) {
      homes.push([b.id, ancestors(b.id).map(titleOf).join(' › ')]);
    }
  }
  if (!homes.length) {
    const parents = Object.keys(st.doc?.placement ?? {}).filter(k => allowedIn(k, kind));
    toast(t().cannotPlace(kindName(kind), parents.map(kindName).join(', ')), true, false);
    return;
  }
  chooseDestination(t().newOf(kindName(kind)), homes, id => void createAt(kind, id));
};

$('panel').addEventListener('click', ev => {
  if (!ed.on || !(ev.target as Element).closest('[data-connect]')) return;
  const from = st.selected;
  const choices: [string, string][] = scene().nodes
    .filter(n => !n.hidden && n.key !== from && n.change !== 'removed')
    .map(n => [n.key, n.title + ' · ' + titleOf(n.box)]);
  if (!choices.length) { toast(t().noHits, true, false); return; }
  chooseDestination(t().connectAction, choices, to => openPicker(from, to, innerWidth / 2 - 160, innerHeight / 2 - 100));
});

function renderPalette() {
  const el = $('palette');
  el.hidden = !ed.on;
  if (!ed.on) return;
  const tr = t();
  el.setAttribute('aria-label', tr.paletteTitle);
  el.innerHTML = `<button type="button" data-undo title="${tr.undo} (⌘Z)" aria-label="${tr.undo}" ${ed.undo ? '' : 'disabled'}>${glyph('undo')}</button>` + PALETTE_KINDS.map(k =>
    `<button type="button" class="pal-item" data-kind="${k}" title="${esc(tr.paletteItem(kindName(k)))}">` +
    `<span style="color:${esc(theme.node[k] ?? theme.fallback)}">${glyph(k, 20)}</span><span>${esc(kindName(k))}</span></button>`).join('');
}

// ── draw a connection ───────────────────────────────────────────────────────
// Dragging the + of the selected resource draws a line that follows the
// pointer; letting go over another resource asks for the kind (and evidence)
// and writes a connection with via = "manual".
const CONNECT_KINDS = ['http', 'sql', 'cache', 'queue', 's3', 'storage', 'kv', 'dns', 'deploy', 'other'];
interface Connecting { from: string; line: THREE.Line; target: string }
let connecting: Connecting | null = null;

function setConnectTarget(key: string) {
  if (!connecting || connecting.target === key) return;
  if (connecting.target) nodeObjs.get(connecting.target)?.label.classList.remove('drop');
  connecting.target = key;
  if (key) nodeObjs.get(key)?.label.classList.add('drop');
}

function startConnect(from: string) {
  cancelConnect();
  closePicker();
  const a = anchor(from);
  if (!a) return;
  const geo = new THREE.BufferGeometry().setFromPoints([a, a.clone()]);
  const line = new THREE.Line(geo, new THREE.LineDashedMaterial({ color: theme.accent, dashSize: 0.4, gapSize: 0.25 }));
  line.computeLineDistances();
  world.add(line);
  connecting = { from, line, target: '' };
  controls.enabled = false;
  renderer.domElement.style.cursor = 'crosshair';
  requestRender();
}

function cancelConnect() {
  if (!connecting) return;
  setConnectTarget('');
  world.remove(connecting.line);
  connecting.line.geometry.dispose();
  (connecting.line.material as THREE.Material).dispose();
  connecting = null;
  controls.enabled = true;
  renderer.domElement.style.cursor = '';
  labelsDirty = true;
  requestRender();
}

window.addEventListener('pointermove', ev => {
  if (!connecting) return;
  const a = anchor(connecting.from);
  if (!a) return;
  const hit = document.elementFromPoint(ev.clientX, ev.clientY)?.closest<HTMLElement>('.nl')?.dataset.key ?? pick(ev).node;
  const target = hit && hit !== connecting.from && !hit.startsWith(GHOST) ? hit : '';
  setConnectTarget(target);
  let end = target ? anchor(target) : null;
  if (!end) {
    dragPlane.set(new THREE.Vector3(0, 1, 0), -a.y);
    end = ray.ray.intersectPlane(dragPlane, dragPoint) ? dragPoint.clone() : a.clone();
  }
  connecting.line.geometry.setFromPoints([a, end]);
  connecting.line.computeLineDistances();
  labelsDirty = true;
  requestRender();
});

window.addEventListener('pointerup', ev => {
  if (!connecting) return;
  const { from, target } = connecting;
  cancelConnect();
  downAt = null;
  if (target) openPicker(from, target, ev.clientX, ev.clientY);
}, true);

let picking: { from: string; to: string } | null = null;

function openPicker(from: string, to: string, x: number, y: number) {
  const tr = t();
  picking = { from, to };
  const el = $('connectpick');
  el.innerHTML = `<p class="cp-title">${esc(tr.connectTitle(titleOf(from), titleOf(to)))}</p>` +
    `<div class="cp-kinds">${CONNECT_KINDS.map(k => `<button type="button" data-ck="${k}" style="--c:${esc(theme.edge[k] ?? theme.edge.other)}">${esc(tr.edgeKind[k] ?? k)}</button>`).join('')}</div>` +
    `<input class="cp-note" maxlength="300" placeholder="${esc(tr.connectNote)}">` +
    `<button type="button" class="cp-cancel" data-ck="">${esc(tr.cancel)}</button>`;
  el.hidden = false;
  const w = el.offsetWidth, h = el.offsetHeight;
  el.style.left = `${Math.max(8, Math.min(x + 12, innerWidth - w - 8))}px`;
  el.style.top = `${Math.max(8, Math.min(y + 12, innerHeight - h - 8))}px`;
  el.querySelector<HTMLButtonElement>('[data-ck]')?.focus();
}

function closePicker() {
  picking = null;
  $('connectpick').hidden = true;
}

$('connectpick').addEventListener('click', ev => {
  const btn = (ev.target as HTMLElement).closest<HTMLElement>('[data-ck]');
  if (!btn || !picking) return;
  const kind = btn.dataset.ck ?? '';
  const { from, to } = picking;
  const note = $('connectpick').querySelector<HTMLInputElement>('.cp-note')?.value.trim() ?? '';
  closePicker();
  if (kind) void edit({ op: 'connect', key: from, to, kind, note, target: targetOf() });
});

$('connectpick').addEventListener('keydown', ev => {
  if (ev.key === 'Escape') { ev.stopPropagation(); closePicker(); }
});

// ── new plan ────────────────────────────────────────────────────────────────
function openNewPlan(at: DOMRect) {
  const tr = t();
  closePicker();
  const el = $('connectpick');
  el.innerHTML = `<p class="cp-title">${esc(tr.newSpaceTitle)}</p><input class="cp-note np-title" maxlength="120">` +
    `<div class="cp-row"><button type="button" class="btn primary" data-np="current">${esc(tr.fromCurrent)}</button>` +
    `<button type="button" class="btn" data-np="empty">${esc(tr.fromEmpty)}</button>` +
    `<button type="button" class="cp-cancel" data-np="">${esc(tr.cancel)}</button></div>`;
  el.hidden = false;
  // Next to the button that opened it, kept on screen.
  const right = at.right + 8 + el.offsetWidth < innerWidth;
  el.style.left = `${Math.max(8, right ? at.right + 8 : Math.min(at.left, innerWidth - el.offsetWidth - 8))}px`;
  el.style.top = `${Math.max(8, Math.min(right ? at.top - 8 : at.bottom + 8, innerHeight - el.offsetHeight - 8))}px`;
  el.querySelector<HTMLInputElement>('.np-title')?.focus();
}

// createSpace makes a work space from the title in the box: a copy of the
// current map, or an empty one (docs/SPACES.md).
function createSpace(from: string) {
  const title = $('connectpick').querySelector<HTMLInputElement>('.np-title')?.value.trim() ?? '';
  closePicker();
  if (title) void edit({ op: 'new_space', title, from });
}

$('connectpick').addEventListener('click', ev => {
  const np = (ev.target as HTMLElement).closest<HTMLElement>('[data-np]');
  if (!np) return;
  if (np.dataset.np) createSpace(np.dataset.np); else closePicker();
});
$('connectpick').addEventListener('keydown', ev => {
  if (ev.key === 'Enter' && (ev.target as HTMLElement).classList.contains('np-title')) { ev.preventDefault(); createSpace('current'); }
});
