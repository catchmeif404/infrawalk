import * as T from 'three';
import { OrbitControls } from 'three/addons/controls/OrbitControls.js';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js';
import '@fontsource/outfit/latin-500.css';
import '@fontsource/outfit/latin-700.css';
import '@fontsource/jetbrains-mono/latin-500.css';
import { makeIcon } from '../src/icons';
import { iconKind } from '../src/sculpt';
import { DARK, LIGHT } from '../src/theme';
import type { Document, Edge } from '../src/types';
import { makeWorld, providers, roomHeights } from './model';
import { takeToken, readHeaders } from '../src/edit';
import { currentLang, toggleLang } from '../src/i18n';
import { gradeEdge, groupByLevel, LEVEL_LABEL, REASON_TEXT } from '../src/evidence';
import { conduit, updatePath } from './cabling';
import { enclosure } from './enclosure';
import { digest, MAX_DRAWN, strength } from './live';
import type { Contact, Digest, LivePeer, LiveSnapshot } from './live';
import './world.css';

const $ = (id: string) => document.getElementById(id)!;
const text = (id: string, value: string) => {
  $(id).textContent = value;
};
const v = (x = 0, y = 0, z = 0) => new T.Vector3(x, y, z);
const esc = (s: string) =>
  s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
let ko = currentLang() === 'ko';
const t = (a: string, b: string) => (ko ? b : a);
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;

async function start() {
  const params = new URLSearchParams(location.hash.slice(1));
  const showroom = import.meta.env.MODE === 'showroom';
  if (!showroom) takeToken();
  const back = new URLSearchParams();
  for (const param of ['space', 'scene', 'box', 'sel']) if (params.get(param)) back.set(param, params.get(param)!);
  $('map').onclick = () => location.assign('../#' + back.toString());
  const response = await fetch(showroom ? '../store.json' : '../api/scene', {
    cache: 'no-store',
    headers: showroom ? {} : readHeaders(),
  });
  if (!response.ok) throw Error('scene');
  const data: Document = await response.json();
  const source =
    (params.has('space')
      ? data.spaces?.find((s) => s.name === params.get('space'))
      : data.targets?.find((s) => s.name === params.get('scene'))) ?? data.current;
  const {
    nodes,
    boxes,
    floors,
    positions,
    roots,
    edges,
    path,
    journey: defaultRoute,
    impact,
    flight: routeFor,
  } = makeWorld(source);
  let journey = defaultRoute;
  let analysis: ReturnType<typeof impact> | undefined;
  if (!floors.size) {
    text(
      'loading',
      t(
        'No visible resources. Return to Map to add a resource.',
        '표시할 공간이 없습니다. Map에서 리소스를 추가하세요.',
      ),
    );
    return;
  }
  const paths = new Map([...nodes.keys(), ...boxes.keys()].map((k) => [k, path(k)]));
  const title = (key: string) => nodes.get(key)?.title ?? boxes.get(key)?.title ?? '';
  const provider = (key: string) => {
    const src = boxes.get(path(key)[0])?.provider;
    return src && Object.hasOwn(providers, src) ? src : 'outside';
  };
  const name = (key: string) => {
    const tag = boxes.get(key)?.provider ? providers[provider(key)] : null;
    if (!tag) return title(key);
    return roots.some((b) => b.id !== key && provider(b.id) === provider(key)) ? tag + ' · ' + title(key) : tag;
  };
  const keys = [...boxes.keys(), ...nodes.keys()];
  const canvas = $('view') as HTMLCanvasElement;
  const gl = new T.WebGLRenderer({ canvas, antialias: true, alpha: false });
  gl.setPixelRatio(Math.min(devicePixelRatio, 2));
  gl.shadowMap.enabled = true;
  gl.shadowMap.type = T.PCFSoftShadowMap;
  gl.shadowMap.autoUpdate = false;
  const scene = new T.Scene();
  const extent = Math.max(80, ...[...floors.values()].map((f) => Math.hypot(f.x, f.z) + Math.max(f.w, f.d)));
  const camera = new T.PerspectiveCamera(39, 1, 0.1, extent * 20);
  const controls = new OrbitControls(camera, canvas);
  controls.enableDamping = true;
  controls.dampingFactor = 0.12;
  controls.minDistance = 4;
  controls.maxDistance = 210;
  controls.maxPolarAngle = Math.PI * 0.485;
  controls.screenSpacePanning = false;
  let dirty = true;
  controls.addEventListener('change', () => {
    dirty = true;
  });
  const sky = new T.HemisphereLight(0xdcebff, 0x7f95cf, 1.8);
  const sun = new T.DirectionalLight(0xfff7ee, 2.6);
  sun.position.set(-35, 65, 28);
  sun.castShadow = true;
  Object.assign(sun.shadow.camera, { left: -59, right: 59, top: 59, bottom: -59, near: 1, far: 180 });
  sun.shadow.mapSize.set(2048, 2048);
  sun.shadow.normalBias = 0.035;
  const rim = new T.DirectionalLight(0x86baff, 1.4);
  rim.position.set(4, 12, -45);
  scene.add(sun, sky, rim);
  const district: Record<string, string> = {
    aws: '#7aaaff',
    cloudflare: '#ffae54',
    supabase: '#44dcb2',
    railway: '#bf9dff',
    outside: '#9aaec9',
  };
  const standard = (color: string, metalness = 0.18) =>
    new T.MeshStandardMaterial({ color, metalness, roughness: 0.53 });
  const plain = (color: string) => new T.MeshBasicMaterial({ color });
  const steel = standard('#293c5b'),
    trim = standard('#17283f'),
    deck = standard('#405775'),
    cap = standard('#6d89a9');
  const windowMat = standard('#142036', 0.5);
  const ground = new T.Mesh(new T.PlaneGeometry(extent * 12, extent * 12), plain('#0e1a31'));
  ground.rotation.x = -Math.PI / 2;
  ground.position.y = -0.12;
  ground.receiveShadow = true;
  scene.add(ground);
  const shadows = new T.Mesh(new T.PlaneGeometry(extent * 3, extent * 3), new T.ShadowMaterial({ opacity: 0.4 }));
  shadows.rotation.x = -Math.PI / 2;
  shadows.position.y = -0.11;
  shadows.receiveShadow = true;
  scene.add(shadows);
  const grid = new T.GridHelper(360, 180, 0x3a5784, 0x263d5a);
  grid.position.y = -0.1;
  grid.material.transparent = true;
  grid.material.opacity = 0.42;
  scene.add(grid);
  const batch = new Map<T.Material, T.BufferGeometry[]>();
  const cube = new T.BoxGeometry();
  const geometry = new Map<string, T.BufferGeometry>();
  // Batch small structural details per floor, leaving only the shells and icons pickable.
  function block(
    parent: T.Group,
    mat: T.Material,
    x: number,
    y: number,
    z: number,
    w: number,
    h: number,
    d: number,
    key?: string,
  ) {
    if (!key) {
      const list = batch.get(mat) ?? [];
      batch.set(mat, list);
      list.push(cube.clone().scale(w, h, d).translate(x, y, z));
      return;
    }
    const cache = [w, h, d].join(',');
    if (!geometry.has(cache)) geometry.set(cache, new RoundedBoxGeometry(w, h, d, 2, Math.min(0.21, h * 0.28)));
    const mesh = new T.Mesh(geometry.get(cache), mat);
    mesh.position.set(x, y, z);
    mesh.castShadow = mesh.receiveShadow = true;
    mesh.userData.key = key;
    parent.add(mesh);
    pickers.push(mesh);
  }
  function flush(parent: T.Group) {
    batch.forEach((parts, mat) => {
      const mesh = new T.Mesh(mergeGeometries(parts), mat);
      mesh.receiveShadow = true;
      parent.add(mesh);
      parts.forEach((g) => g.dispose());
    });
    batch.clear();
  }
  const pickers: T.Mesh[] = [];
  const decks = new Map<string, T.Group>();
  const resources = new Map<
    string,
    { group: T.Group; top: number; compact?: (small: boolean) => void; ring: T.Mesh }
  >();
  const tags = new Map<string, HTMLButtonElement>();
  const rooms = new Map<string, ReturnType<typeof enclosure>>();
  let heights: ReturnType<typeof roomHeights>;
  let layerGap = 0;
  function ceiling(key: string, amount: number) {
    const h = heights.get(key);
    return h ? T.MathUtils.lerp(h.packed, h.split, amount) : 4;
  }
  const neon = plain('#72bcff');

  for (const [id, f] of floors) {
    const group = new T.Group();
    scene.add(group);
    decks.set(id, group);
    const { w, d, rise } = f;
    const b = boxes.get(id)!;
    const c = plain(district[provider(id)] ?? '#8db6ff');
    const isCluster = b.kind === 'cluster';
    const h = f.level === 0 ? 1.3 : 0.54;
    block(group, f.level === 0 ? steel : deck, 0, -h / 2, 0, w, h, d, id);
    block(group, trim, 0, -h - 0.12, 0, w - 0.5, 0.28, d - 0.5);
    if (!f.level) {
      // Service conduits and recessed vents on the foundation.
      const footing = f.y - h;
      if (footing > 0.45) block(group, trim, 0, -h - footing / 2, 0, w - 1.8, footing, d - 1.8);
      for (const side of [-1, 1]) {
        for (let x = 1.4; x < w - 1; x += 1.35) {
          block(group, windowMat, x - w / 2, -0.78, (side * d) / 2, 0.9, 0.53, 0.05);
          block(group, c, x - w / 2, -0.71, side * (d / 2 + 0.03), 0.48, 0.06, 0.04);
        }
        for (let z = 1; z < d - 1; z += 1.35)
          block(group, trim, (side * w) / 2, -0.78, z - d / 2, 0.05, 0.67, 0.9);
      }
    }
    if (b.kind === 'project' || b.kind === 'subnet' || b.kind === 'vpc' || b.kind === 'global') {
      for (const side of [-1, 1]) {
        block(group, windowMat, 0, -rise / 2, side * (d / 2 - 0.8), w - 1.5, rise - 0.16, 0.13);
        block(group, windowMat, side * (w / 2 - 0.8), -rise / 2, 0, 0.13, rise - 0.16, d - 1.5);
        for (let x = 1; x < w - 1; x += 1.55) {
          block(group, steel, x - w / 2, -rise / 2, side * (d / 2 - 0.68), 0.23, rise, 0.24);
          block(group, c, x - w / 2 + 0.43, -rise * 0.65, side * (d / 2 - 0.69), 0.34, 0.09, 0.13);
        }
        for (let z = 1; z < d - 1; z += 1.55)
          block(group, steel, side * (w / 2 - 0.68), -rise / 2, z - d / 2, 0.24, rise, 0.23);
      }
    }
    // Recessed window bands make the cluster a multi-storey, open-roof building.
    if (isCluster) {
      block(group, windowMat, 0, -rise / 2, 0, w - 0.52, rise - 0.24, d - 0.52, id);
      for (let j = 0; j < 3; j++) {
        const y = -1 - j;
        block(group, steel, 0, y - 0.38, 0, w - 0.3, 0.2, d - 0.3);
        for (const s of [-1, 1]) {
          for (let x = 1; x < w - 1; x += 0.92)
            block(
              group,
              (j + Math.round(x)) % 4 ? neon : deck,
              x - w / 2,
              y,
              s * (d / 2 - 0.22),
              0.66,
              0.29,
              0.09,
            );
          for (let z = 1; z < d - 1; z += 0.92)
            block(
              group,
              (j + Math.round(z)) % 4 ? neon : deck,
              s * (w / 2 - 0.22),
              y,
              z - d / 2,
              0.09,
              0.29,
              0.66,
            );
        }
      }
    }
    for (const s of [-1, 1]) {
      block(group, c, 0, -0.2, (s * d) / 2, w - 0.46, 0.075, 0.035);
      block(group, c, (s * w) / 2, -0.2, 0, 0.035, 0.075, d - 0.46);
      for (const u of [-1, 1]) {
        block(group, trim, s * (w / 2 - 0.69), -rise / 2, u * (d / 2 - 0.69), 0.68, rise, 0.68);
        block(group, cap, s * (w / 2 - 0.69), -0.13, u * (d / 2 - 0.69), 0.72, 0.29, 0.72);
      }
    }
    if (isCluster) {
      for (const side of [-1, 1]) {
        for (const x of [-w / 2 + 0.25, 0, w / 2 - 0.25])
          block(group, cap, x, 1.05, side * (d / 2 - 0.25), 0.11, 2.15, 0.11);
        block(group, trim, 0, 0.05, side * (d / 2 - 0.65), w - 1.5, 0.07, 0.31);
        block(group, neon, 0, 0.1, side * (d / 2 - 0.65), w - 1.65, 0.03, 0.055);
      }
    }
    for (let x = -w / 2 + 1; x < w / 2 - 1; x += 2) block(group, steel, x, 0.012, 0, 0.035, 0.018, d - 0.6);
    for (let z = -d / 2 + 1; z < d / 2 - 1; z += 2) block(group, steel, 0, 0.012, z, w - 0.6, 0.018, 0.035);
    flush(group);
  }
  for (const [key, n] of nodes) {
    const f = floors.get(n.box)!,
      p = positions.get(key)!;
    const group = new T.Group();
    decks.get(n.box)!.add(group);
    group.position.set(p.x - f.x, 0, p.z - f.z);
    const h =
      (
        {
          database: 2.5,
          service: 1.65,
          cache: 1.25,
          load_balancer: 1.4,
          queue: 1.65,
          function: 1.2,
          website: 1.4,
        } as Record<string, number>
      )[n.kind] ?? 0.55;
    block(group, trim, 0, h / 2, 0, 2.44, h, 2.41, key);
    block(group, cap, 0, h, 0, 2.5, 0.12, 2.5);
    for (let y = 0.22; y < h - 0.12; y += 0.42) {
      for (const side of [-1, 1]) {
        block(group, windowMat, 0, y, side * 1.21, 2.14, 0.3, 0.04);
        block(group, steel, side * 1.22, y, 0, 0.04, 0.22, 2.14);
        for (let j = -2; j <= 2; j++)
          block(group, (j + Math.round(y * 2)) % 3 === 0 ? cap : neon, j * 0.4, y, side * 1.24, 0.24, 0.12, 0.035);
      }
    }
    for (const z of [-1.48, 1.48]) block(group, cap, 0, 0.058, z, 2.4, 0.085, 0.08);

    flush(group);
    const ring = new T.Mesh(new T.TorusGeometry(1.62, 0.095, 6, 48), plain('#53efff'));
    ring.rotation.x = Math.PI / 2;
    ring.position.y = h + 0.15;
    group.add(ring);
    resources.set(key, { group, top: h, ring });
  }
  let light = false,
    spread = 0,
    goal = 0,
    selected = '',
    scope = '',
    hover = '',
    wires = true;
  function paint() {
    document.documentElement.classList.toggle('light', light);
    const color = light ? '#dae6f4' : '#0b1628';
    scene.background = new T.Color(color);
    scene.fog = new T.FogExp2(color, light ? 0.0025 : 0.002);
    ground.material.color.set(light ? '#e9f0fa' : '#0c1525');
    grid.material.opacity = light ? 0.12 : 0.48;
    shadows.material.opacity = light ? 0.17 : 0.55;
    trim.color.set(light ? '#607592' : '#17283f');
    deck.color.set(light ? '#cad9ea' : '#405775');
    steel.color.set(light ? '#90aacf' : '#293c5b');
    cap.color.set(light ? '#e2eefa' : '#6d89a9');
    sky.intensity = light ? 1.55 : 1.85;
    sun.intensity = light ? 2 : 2.65;
    for (const [key, r] of resources) {
      const old = r.group.getObjectByName('icon');
      if (old) {
        old.removeFromParent();
        old.traverse((obj) => {
          if (obj instanceof T.Mesh) {
            obj.material.dispose();
            pickers.splice(pickers.indexOf(obj), 1);
          }
        });
      }
      const icon = makeIcon(iconKind(nodes.get(key)!), light ? LIGHT : DARK, false, false);
      const h = r.ring.position.y - 0.08;
      icon.group.name = 'icon';
      icon.group.position.y = h;
      icon.group.scale.setScalar(1.52);
      icon.group.traverse((obj) => {
        if (obj instanceof T.Mesh) {
          obj.userData.key = key;
          obj.material.transparent = false;
          pickers.push(obj);
        }
      });
      r.group.add(icon.group);
      r.top = h + icon.height * 1.52;
      r.compact = icon.setCompact;
    }
    heights = roomHeights(
      floors,
      boxes,
      [...resources].map(([key, r]) => ({ box: nodes.get(key)!.box, top: r.top })),
    );
    layerGap = Math.max(4, ...[...heights.values()].map((h) => h.split)) + 0.85;
    for (const [id] of heights) {
      if (rooms.has(id)) continue;
      const room = enclosure(boxes.get(id)!.kind);
      rooms.set(id, room);
      decks.get(id)!.add(room.group);
    }
    gl.shadowMap.needsUpdate = true;
  }
  // Keep a subdued outline of surrounding districts as orientation cues.
  const context = new Map<string, T.LineSegments>();
  const ghostMaterial = new T.LineBasicMaterial({
    color: 0x789bc9,
    transparent: true,
    opacity: 0.24,
    depthWrite: false,
  });
  for (const [id, f] of floors) {
    const ghost = new T.LineSegments(new T.EdgesGeometry(new T.BoxGeometry(f.w, 0.38, f.d)), ghostMaterial);
    context.set(id, ghost);
    scene.add(ghost);
  }
  const belongs = (key: string) => !scope || !!paths.get(key)?.includes(scope);
  function point(key: string) {
    const r = resources.get(key);
    if (r)
      return decks
        .get(nodes.get(key)!.box)!
        .position.clone()
        .add(r.group.position)
        .add(v(0, r.top + 0.26, 0));
    return decks.get(key)!.position.clone();
  }
  const lanes = new Map<string, number>();
  const portGeometry = new T.OctahedronGeometry(0.23);
  const cables = edges.map((e) => {
    const curve = new T.CatmullRomCurve3([], false, 'catmullrom', 0.25);
    const pipe = new T.Mesh(new T.BufferGeometry(), new T.MeshBasicMaterial({ transparent: true }));
    const pulse = new T.Mesh(new T.SphereGeometry(0.17, 10, 8), plain('#ffffff'));
    scene.add(pipe, pulse);
    const from = nodes.get(e.from)!.box,
      to = nodes.get(e.to)!.box;
    const trunk = JSON.stringify([from, to].sort());
    const lane = lanes.get(trunk) ?? 0;
    lanes.set(trunk, lane + 1);
    const ports =
      from === to
        ? []
        : [0, 1].map(() => {
            const port = new T.Mesh(portGeometry, pipe.material);
            scene.add(port);
            return port;
          });
    return { e, curve, pipe, pulse, from, to, trunk, lane, ports };
  });
  // Observed connections are a layer of their own: dashed, faded by age and
  // kept out of the layout, the routes and the impact analysis.
  const observed = new Map<string, { c: Contact; line: T.Mesh<T.BufferGeometry, T.MeshBasicMaterial>; at: number }>();
  let live = false,
    snapshot: LiveSnapshot | undefined,
    seen: Digest | undefined,
    lost = false,
    ttl = 60;
  function dashes(c: Contact) {
    const a = point(c.from),
      b = point(c.to);
    const curve = new T.QuadraticBezierCurve3(a, a.clone().lerp(b, 0.5).add(v(0, 3 + a.distanceTo(b) * 0.16, 0)), b);
    const count = Math.max(5, Math.min(28, Math.round(curve.getLength() / 1.5)));
    const parts: T.BufferGeometry[] = Array.from({ length: count }, (_, i) => {
      const p = curve.getPointAt((i + 0.2) / count),
        q = curve.getPointAt((i + 0.75) / count);
      return new T.TubeGeometry(new T.LineCurve3(p, q), 1, 0.085, 5, false);
    });
    // An arrowhead near the receiving end when only one direction was seen.
    if (c.oneWay) {
      const cone = new T.ConeGeometry(0.36, 0.95, 8);
      cone.applyQuaternion(new T.Quaternion().setFromUnitVectors(v(0, 1, 0), curve.getTangentAt(0.86)));
      const tip = curve.getPointAt(0.86);
      parts.push(cone.translate(tip.x, tip.y, tip.z));
    }
    const merged = mergeGeometries(parts);
    parts.forEach((g) => g.dispose());
    return merged;
  }
  function placeObserved() {
    for (const o of observed.values()) {
      o.line.geometry.dispose();
      o.line.geometry = dashes(o.c);
    }
  }
  const guides = new T.LineSegments(
    new T.BufferGeometry(),
    new T.LineDashedMaterial({ color: 0x79acfb, dashSize: 0.4, gapSize: 0.25, transparent: true, opacity: 0.6 }),
  );
  scene.add(guides);
  function arrange() {
    const lines: T.Vector3[] = [];
    for (const [key, f] of floors) {
      const group = decks.get(key)!;
      const top = f.y + f.level * spread * layerGap;
      group.position.set(f.x, top, f.z);
      group.visible = belongs(key);
      const ghost = context.get(key)!;
      ghost.position.set(f.x, top - 0.2, f.z);
      ghost.visible = !group.visible;

      const room = rooms.get(key);
      if (room) {
        const height = ceiling(key, spread);
        room.group.position.y = height / 2;
        room.group.scale.set(f.w - 0.16, height, f.d - 0.16);
      }
      if (!f.level || !group.visible || key === scope) continue;
      for (const s of [-1, 1])
        for (const u of [-1, 1]) {
          const p = v(f.x + s * (f.w / 2 - 0.69), top - f.rise, f.z + u * (f.d / 2 - 0.69));
          lines.push(p, p.clone().add(v(0, -spread * layerGap, 0)));
        }
    }
    guides.visible = spread > 0.01;
    guides.geometry.dispose();
    guides.geometry = new T.BufferGeometry().setFromPoints(lines);
    guides.computeLineDistances();
    // Avoid allocating every tube on every animation frame on large maps.
    const transitioning = spread !== goal && cables.length > 80;
    for (const { e, curve, pipe, from, to, lane, ports, pulse } of cables) {
      if (transitioning) {
        pipe.visible = pulse.visible = false;
        for (const port of ports) port.visible = false;
        continue;
      }
      const a = point(e.from),
        b = point(e.to);
      const across = path(e.from)[0] !== path(e.to)[0];
      const y = from === to ? point(from).y : Math.max(a.y, b.y);
      const points = conduit(a, b, floors.get(from)!, floors.get(to)!, y, across, lane % 6);
      updatePath(curve, points);
      ports.forEach((port, i) => port.position.copy(points[i === 0 ? 1 : 3]));
      pipe.geometry.dispose();
      pipe.geometry = new T.TubeGeometry(curve, 32, across ? 0.095 : 0.075, 5, false);
    }
    gl.shadowMap.needsUpdate = true;
    if (spread === goal) placeObserved();
    if (!transitioning) highlight();
  }
  const aim = v(0.46, 0.69, 1).normalize();
  let flight: { time: number; eye: T.Vector3; end: T.Vector3; from: T.Vector3; target: T.Vector3 } | null = null;
  let riding = false,
    started = 0,
    leg = -1;
  const direction = () => camera.position.clone().sub(controls.target).normalize();
  function move(target: T.Vector3, end: T.Vector3, instant = false) {
    if (instant || reduce) {
      flight = null;
      camera.position.copy(end);
      controls.target.copy(target);
      controls.update();
      return;
    }
    flight = { time: performance.now(), eye: camera.position.clone(), from: controls.target.clone(), target, end };
  }
  function fit(instant = false) {
    const bounds = new T.Box3();
    for (const [id, f] of floors) {
      if (!belongs(id)) continue;
      const y = f.y + goal * f.level * layerGap;
      bounds.expandByPoint(v(f.x - f.w / 2, y - f.rise, f.z - f.d / 2));
      bounds.expandByPoint(v(f.x + f.w / 2, y + ceiling(id, goal), f.z + f.d / 2));
    }
    const center = bounds.getCenter(v());
    const dir =
      scope && boxes.get(scope)?.kind === 'cluster'
        ? v(0.18, 0.37, 1).normalize()
        : instant || !scope
          ? aim
          : direction();
    const right = v()
        .crossVectors(v(0, 1, 0), dir)
        .normalize(),
      up = v().crossVectors(dir, right);
    const tan = Math.tan(T.MathUtils.degToRad(camera.fov / 2));
    let distance = 10;
    for (const [id, f] of floors) {
      if (!belongs(id)) continue;
      for (const x of [-1, 1])
        for (const z of [-1, 1])
          for (const h of [-f.rise, ceiling(id, goal)]) {
            const p = v(f.x + (x * f.w) / 2, f.y + goal * f.level * layerGap + h, f.z + (z * f.d) / 2).sub(center);
            const span = Math.max(Math.abs(p.dot(right)) / camera.aspect, Math.abs(p.dot(up)) * 1.14);
            distance = Math.max(distance, (span / tan) * 1.08 + p.dot(dir));
          }
    }
    if (!scope) {
      const vertical = up.clone().multiplyScalar(distance * 0.082);
      center.sub(vertical);
      if (camera.aspect > 1.2) distance *= 0.92;
    }
    if (boxes.get(scope)?.kind === 'cluster') distance *= 0.9;
    controls.maxDistance = Math.max(210, distance * 1.5);
    move(center, center.clone().addScaledVector(dir, distance), instant);
  }
  function fitImpact(instant = false) {
    if (!analysis) return;
    const points = [selected, ...analysis.distance.keys()].map(point);
    const bounds = new T.Box3().setFromPoints(points);
    const center = bounds.getCenter(v());
    const dir = v(0.45, 0.95, 1).normalize();
    const right = v()
      .crossVectors(v(0, 1, 0), dir)
      .normalize();
    const up = v().crossVectors(dir, right);
    const mobile = innerWidth <= 740;
    const tan = Math.tan(T.MathUtils.degToRad(camera.fov / 2));
    const available = mobile ? 0.92 : Math.max(0.33, (innerWidth - 500) / innerWidth);
    let dist = 18;
    for (const pos of points) {
      const rel = pos.clone().sub(center);
      const span = Math.max(
        (Math.abs(rel.dot(right)) + 3) / (camera.aspect * available),
        (Math.abs(rel.dot(up)) + 4) / (mobile ? 0.53 : 0.78),
      );
      dist = Math.max(dist, span / tan + rel.dot(dir));
    }
    // Reserve the lower sheet on phones and the right inspector on desktop.
    if (mobile) center.addScaledVector(up, -dist * tan * 0.34);
    else center.addScaledVector(right, (dist * tan * camera.aspect * 75) / innerWidth);
    controls.maxDistance = Math.max(dist * 1.4, controls.maxDistance);
    move(center, center.clone().addScaledVector(dir, dist), instant);
  }
  function resize() {
    dirty = true;
    const w = canvas.clientWidth,
      h = canvas.clientHeight;
    if (!w || !h) return;
    gl.setSize(w, h, false);
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
    if (analysis) fitImpact(true);
    else if (!selected && !riding) fit(true);
  }
  const byNode = new Map<string, Edge[]>();
  for (const e of edges)
    for (const k of new Set([e.from, e.to])) {
      if (!byNode.has(k)) byNode.set(k, []);
      byNode.get(k)!.push(e);
    }
  const related = (k: string) => byNode.get(k) ?? [];
  const direct = '#ff606e',
    indirect = '#ffb24a';
  const affectedEdges = new Map<Edge, number>();
  let detailLevel = -1;
  function density() {
    const distance = camera.position.distanceTo(controls.target);
    const scale = canvas.clientHeight / (distance * Math.tan(T.MathUtils.degToRad(camera.fov / 2)));
    const next = scale < 14 ? 0 : scale < 32 ? 1 : scale < 54 ? 2 : 3;
    if (next === detailLevel) return;
    detailLevel = next;
    text(
      'density',
      [t('Accounts', '계정'), t('Networks', '네트워크'), t('Services', '서비스'), t('Detail', '상세')][next],
    );
    for (const [key, r] of resources) r.compact?.(next < 2 && key !== selected);
    gl.shadowMap.needsUpdate = true;
    highlight();
  }
  function refreshLevel() {
    detailLevel = -1;
    density();
  }

  const degrees = new Map(keys.map((k) => [k, related(k).length]));
  const bundles = cables
    .filter((c) => !c.lane && lanes.get(c.trunk)! > 1)
    .map((c) => {
      const badge = document.createElement('span');
      badge.textContent = '×' + lanes.get(c.trunk);
      badge.className = 'bundle';
      $('labels').append(badge);
      return { c, badge };
    });
  const neighbors = new Set<string>();
  function highlight() {
    dirty = true;
    neighbors.clear();
    for (const [id, room] of rooms) {
      const focus = id === scope || id === selected || id === hover;
      room.style(light, focus, riding || (!focus && !!selected));
    }
    for (const e of related(selected)) {
      neighbors.add(e.from);
      neighbors.add(e.to);
    }
    for (const [k, r] of resources) {
      const depth = analysis?.distance.get(k);
      r.ring.visible = k === selected || k === hover || !!depth;
      (r.ring.material as T.MeshBasicMaterial).color.set(depth === 1 ? direct : depth ? indirect : '#53efff');
      const icon = r.group.getObjectByName('icon')?.children[0] as T.Mesh | undefined;
      if (icon) {
        const material = icon.material as T.MeshStandardMaterial;
        material.emissive.set(depth === 1 ? direct : depth ? indirect : '#000000');
        material.emissiveIntensity = depth ? 0.58 : 0;
        material.color.setScalar(analysis && !depth && k !== selected ? 0.21 : 1);
      }
    }
    for (const { e, pipe, pulse, ports, lane, from, to } of cables) {
      const depth = affectedEdges.get(e);
      const active = riding ? journey[leg] === e : analysis ? !!depth : selected === e.from || selected === e.to;
      const across = paths.get(e.from)![0] !== paths.get(e.to)![0];
      const show = detailLevel === 0 ? across && lane === 0 : detailLevel === 1 ? from !== to && lane === 0 : true;
      pipe.visible =
        !(spread !== goal && cables.length > 80) &&
        (riding ? active : wires && (active || (!analysis && show))) &&
        belongs(e.from) &&
        belongs(e.to);
      pipe.material.color.set(
        depth === 1
          ? direct
          : depth
            ? indirect
            : active
              ? riding
                ? '#41efce'
                : '#49cbff'
              : light
                ? '#2268d6'
                : '#659dff',
      );
      pipe.material.opacity = active ? 1 : selected || riding ? 0.1 : 0.68;
      pipe.material.depthWrite = active;
      pulse.visible = pipe.visible && active && !reduce && !analysis;
      for (const port of ports) port.visible = pipe.visible;
    }
    fadeObserved();
  }
  function fadeObserved() {
    const now = performance.now();
    for (const [id, o] of observed) {
      const left = strength(o.c.age + (now - o.at) / 1000, ttl);
      if (!left) {
        dropObserved(id);
        continue;
      }
      const near = selected === o.c.from || selected === o.c.to;
      o.line.visible = live && !riding && !analysis && spread === goal && belongs(o.c.from) && belongs(o.c.to);
      o.line.material.color.set(o.c.oneWay ? (light ? '#a35600' : '#ffc45c') : light ? '#08785b' : '#4be3b4');
      o.line.material.opacity = (0.15 + 0.7 * left) * (nodes.has(selected) && !near ? 0.3 : 1);
      dirty = true;
    }
  }
  function dropObserved(id: string) {
    const o = observed.get(id)!;
    o.line.removeFromParent();
    o.line.geometry.dispose();
    o.line.material.dispose();
    observed.delete(id);
    dirty = true;
  }
  function choose(key: string) {
    stop();
    selected = key;
    if (!belongs(key)) {
      scope = '';
      arrange();
    }
    const p = point(key);
    const dir = direction();
    if (dir.y < 0.42) dir.setY(0.56).normalize();
    const f = floors.get(key);
    const distance = f
      ? Math.max(f.w, f.d) * 1.55
      : Math.min(27, Math.max(16, camera.position.distanceTo(controls.target) * 0.65));
    if (f && rooms.has(key)) p.y += ceiling(key, spread) / 2;
    if (innerWidth > 740)
      p.addScaledVector(
        v()
          .crossVectors(v(0, 1, 0), dir)
          .normalize(),
        distance * 0.11,
      );
    else p.y -= distance * 0.08;
    move(p, p.clone().addScaledVector(dir, distance));
    highlight();
    ui();
  }
  function enter(id: string, instant = false) {
    stop();
    selected = '';
    scope = id;
    hover = '';
    arrange();
    highlight();
    fit(instant);
    ui();
  }
  function stop() {
    riding = false;
    analysis = undefined;
    affectedEdges.clear();
    leg = -1;
    $('trip').hidden = true;
    flight = null;
  }
  function tour() {
    if (riding) {
      choose(selected || journey[0].from);
      return;
    }
    journey = nodes.has(selected) ? routeFor(selected) : defaultRoute;
    if (!journey.length) return;
    stop();
    scope = '';
    selected = '';
    hover = '';
    flight = null;
    riding = true;
    held.clear();
    started = performance.now();
    leg = -1;
    arrange();
    highlight();
    ui();
  }
  function describe(e: Edge) {
    return e.note || e.evidence || e.via || e.kind;
  }
  function tickRide(now: number, dt: number) {
    const pos = (now - started) / 3900;
    if (pos >= journey.length) {
      choose(journey[journey.length - 1].to);
      return;
    }
    const i = Math.floor(pos),
      e = journey[i];
    const curve = cables.find((x) => x.e === e)!.curve;
    if (leg !== i) {
      leg = i;
      selected = e.from;
      highlight();
      $('trip').hidden = false;
      $('trip').innerHTML =
        '<small>' +
        t('ROUTE', '연결 경로') +
        ' &nbsp; 0' +
        (i + 1) +
        ' / 0' +
        journey.length +
        ' · ' +
        esc(e.kind.toUpperCase()) +
        '</small><strong>' +
        esc(title(e.from)) +
        ' → ' +
        esc(title(e.to)) +
        '</strong><p>' +
        esc(describe(e)) +
        '</p>';
    }
    const u = T.MathUtils.smoothstep(pos - i, 0.1, 0.88);
    const target = curve.getPointAt(u);
    const ahead = curve.getPointAt(Math.min(u + 0.19, 1));
    const desired = target.clone().lerp(ahead, 0.35);
    const tangent = curve.getTangentAt(0.5).setY(0).normalize();
    const eye = target
      .clone()
      .addScaledVector(tangent, -11)
      .add(v(tangent.z * 8, 9, -tangent.x * 8));
    // Stay above intervening roofs and slow down at both endpoints.
    eye.y = Math.max(eye.y, 16 + spread * 12);
    desired.y -= 2;
    const mix = 1 - Math.exp(-dt * 0.007);
    camera.position.lerp(eye, mix);
    controls.target.lerp(desired, mix);
  }
  // Adds, refreshes and removes lines only; the 3D layout never moves.
  function receive(next: LiveSnapshot) {
    snapshot = next;
    ttl = next.ttlSeconds;
    seen = digest(next, (key) => nodes.has(key));
    // Over the limit, keep the selected resource's lines and those already
    // drawn, so equally recent links do not swap places on every poll.
    const rank = (c: Contact) => (c.from === selected || c.to === selected ? 0 : observed.has(c.id) ? 1 : 2);
    const drawn = [...seen.contacts].sort((a, b) => rank(a) - rank(b)).slice(0, MAX_DRAWN);
    const ids = new Set(drawn.map((c) => c.id));
    for (const id of [...observed.keys()]) if (!ids.has(id)) dropObserved(id);
    for (const c of drawn) {
      const old = observed.get(c.id);
      if (old && old.c.oneWay === c.oneWay && old.c.from === c.from) {
        old.c = c;
        old.at = performance.now();
        continue;
      }
      if (old) dropObserved(c.id);
      const line = new T.Mesh(dashes(c), new T.MeshBasicMaterial({ transparent: true, depthWrite: false }));
      scene.add(line);
      observed.set(c.id, { c, line, at: performance.now() });
    }
    fadeObserved();
  }
  async function poll() {
    if (!live) return;
    if (!document.hidden) {
      try {
        const res = await fetch('../api/live', { cache: 'no-store', headers: readHeaders() });
        if (!res.ok) throw Error('live');
        const next: LiveSnapshot = await res.json();
        if (!live) return;
        lost = false;
        receive(next);
      } catch {
        lost = true;
      }
      liveUI();
    }
    timer = window.setTimeout(poll, 2000);
  }
  let timer = 0;
  $('live').onclick = () => {
    live = !live;
    clearTimeout(timer);
    if (live) void poll();
    else {
      for (const id of [...observed.keys()]) dropObserved(id);
      snapshot = seen = undefined;
      lost = false;
    }
    highlight();
    ui();
  };
  function setHTML(el: HTMLElement, html: string) {
    // Replacing equal markup every poll would take the focus away.
    if (el.dataset.html === html) return;
    const key = el.contains(document.activeElement) ? (document.activeElement as HTMLElement).dataset.key : undefined;
    el.dataset.html = html;
    el.innerHTML = html;
    if (key) el.querySelector<HTMLElement>('[data-key="' + CSS.escape(key) + '"]')?.focus();
  }
  function liveUI() {
    const bar = $('livebar');
    bar.hidden = !live || riding || !!analysis;
    const count = (n: number, label: string) => '<span><b>' + n + '</b> ' + label + '</span>';
    const jump = (key: string, label: string) =>
      '<button data-key="' + esc(key) + '">' + esc(label) + '</button>';
    if (!bar.hidden) {
      const notes: string[] = [];
      if (lost) notes.push(t('Cannot reach the server. Lines keep fading.', '서버에 연결할 수 없습니다. 선은 계속 흐려집니다.'));
      else if (snapshot?.ended) notes.push(t('The input ended. No new observations.', '입력이 끝나 새 관측이 없습니다.'));
      if (snapshot?.invalid) notes.push(t(snapshot.invalid + ' unreadable lines', '읽지 못한 줄 ' + snapshot.invalid + '개'));
      if (snapshot?.dropped) notes.push(t(snapshot.dropped + ' over the limit', '한도 초과 ' + snapshot.dropped + '개'));
      const extra = (seen?.contacts.length ?? 0) - MAX_DRAWN;
      if (extra > 0) notes.push(t(extra + ' links not drawn', '선으로 그리지 않은 연결 ' + extra + '개'));
      setHTML(
        bar,
        '<small>' +
          t('LIVE · LAST ', 'LIVE · 최근 ') +
          Math.round(ttl) +
          t('s', '초') +
          '</small><div class="counts">' +
          count(seen?.contacts.length ?? 0, t('observed links', '관측된 연결')) +
          count(seen?.transient ?? 0, t('peers not on the map', '지도에 없는 피어')) +
          '</div>' +
          (seen?.quiet.length
            ? '<p class="quiet">' +
              t('No recent observation', '최근 관측 없음') +
              '</p>' +
              seen.quiet.slice(0, 5).map((p) => jump(p.key, title(p.key))).join('') +
              (seen.quiet.length > 5 ? '<em>+' + (seen.quiet.length - 5) + '</em>' : '')
            : '') +
          (seen?.oneWay.length
            ? '<p class="oneway">' +
              t('One direction only', '한 방향만 관측') +
              '</p>' +
              seen.oneWay
                .slice(0, 5)
                .map((c) => jump(c.from, title(c.from) + ' → ' + title(c.to)))
                .join('') +
              (seen.oneWay.length > 5 ? '<em>+' + (seen.oneWay.length - 5) + '</em>' : '')
            : '') +
          notes.map((n) => '<p>' + esc(n) + '</p>').join(''),
      );
    }
    const list = document.getElementById('livepeers');
    if (!list) return;
    const mine = seen?.contacts.filter((c) => c.from === selected || c.to === selected) ?? [];
    const peer: LivePeer | undefined = snapshot?.peers.find((p) => p.key === selected);
    const outside = [
      peer?.inbound ? t(peer.inbound + ' unlisted peers in', '지도에 없는 피어 ' + peer.inbound + '개가 들어옴') : '',
      peer?.outbound ? t(peer.outbound + ' unlisted peers out', '지도에 없는 피어 ' + peer.outbound + '개로 나감') : '',
    ].filter(Boolean);
    setHTML(
      list,
      '<small>' +
        t('OBSERVED LIVE', '실시간 관측') +
        ' · ' +
        mine.length +
        '</small>' +
        mine
          .slice(0, 50)
          .map((c) => {
            const other = c.from === selected ? c.to : c.from;
            const sign = c.oneWay ? (c.from === selected ? '↗' : '↙') : '⇄';
            return (
              '<button class="row" data-key="' +
              esc(other) +
              '">' +
              sign +
              '<span>' +
              esc(title(other)) +
              '</span><em>' +
              esc(c.kind) +
              '</em></button>'
            );
          })
          .join('') +
        outside.map((line) => '<p>' + line + '</p>').join('') +
        (!mine.length && !outside.length ? '<p>' + t('No recent observation', '최근 관측 없음') + '</p>' : ''),
    );
  }
  function ui() {
    dirty = true;
    document.documentElement.lang = ko ? 'ko' : 'en';
    text('status', t('WORLD · READ ONLY', 'WORLD · 읽기 전용'));
    text('lang', ko ? 'EN' : '한국어');
    text('theme', light ? '☾' : '☀');
    $('theme').title = t('Switch theme', '테마 전환');
    ($('search') as HTMLInputElement).placeholder = t('Find a resource or place', '리소스 또는 공간 찾기');
    text('home', t('⌂  Overview', '⌂  전체 보기'));
    text('explode', t('⇳  Layers', '⇳  층 펼치기'));
    text('wires', t('⌁  Links', '⌁  연결'));
    text('ride', riding ? t('■  Stop', '■  정지') : t('▶  Fly route', '▶  경로 비행'));
    $('explode').setAttribute('aria-pressed', String(!!goal));
    $('wires').setAttribute('aria-pressed', String(wires));
    $('ride').hidden = !riding && !(nodes.has(selected) ? routeFor(selected) : defaultRoute).length;
    ($('wires') as HTMLButtonElement).disabled = !!analysis || riding;
    $('home').title = t('Reset the camera', '전체 시점 복원');
    $('explode').title = t('Separate floors by containment depth', '소속 계층에 따라 층 분리');
    $('ride').title = t(
      'Follow configured dependencies, not live traffic',
      '실시간 트래픽이 아닌 설정상 연결 경로',
    );
    $('plus').setAttribute('aria-label', t('Zoom in', '확대'));
    $('minus').setAttribute('aria-label', t('Zoom out', '축소'));
    $('search').setAttribute('aria-label', t('Search', '검색'));
    text('hint', t('WASD move · Q/E height', 'WASD 이동 · Q/E 높이'));
    const crumb = (k: string) =>
      '<button data-enter="' +
      esc(k) +
      '">' +
      esc(k ? title(k) : source.title || data.title || t('Map', '지도')) +
      '</button>';
    $('bread').innerHTML = ['', ...path(scope)].map(crumb).join('<span> / </span>');
    const places = [...roots, ...[...boxes.values()].filter((b) => rooms.has(b.id) && !roots.includes(b))];
    const counts = new Map<string, number>();
    for (const key of nodes.keys())
      for (const parent of paths.get(key)!) counts.set(parent, (counts.get(parent) ?? 0) + 1);
    $('places').innerHTML =
      '<small>' +
      t('PLACES', '공간') +
      ' · ' +
      nodes.size +
      t(' resources', '개 리소스') +
      '</small>' +
      places
        .map((b) => {
          const count = counts.get(b.id) ?? 0;
          return (
            '<button data-enter="' +
            esc(b.id) +
            '" aria-pressed="' +
            (scope === b.id) +
            '"><i style="--key:' +
            (rooms.get(b.id)?.tint() ?? district[provider(b.id)] ?? district.outside) +
            '"></i>' +
            '<span>' +
            esc(name(b.id)) +
            '</span>' +
            '<em>' +
            count +
            '</em></button>'
          );
        })
        .join('');
    $('live').hidden = !data.live || source !== data.current;
    text('live', t('◌  Live', '◌  실시간'));
    $('live').setAttribute('aria-pressed', String(live));
    $('live').title = t('Show connections observed recently', '최근 관측된 연결 표시');
    const info = $('info');
    info.hidden = !selected || riding;
    if (info.hidden) {
      liveUI();
      return;
    }
    const n = nodes.get(selected),
      box = boxes.get(selected);
    const list = related(selected);
    const kind = n?.kind || box!.kind;
    const intro =
      '<button class="close" aria-label="' +
      t('Close', '닫기') +
      '" id="dismiss">×</button><small>' +
      esc(kind.toUpperCase()) +
      '</small><h2>' +
      esc(title(selected)) +
      '</h2><p>' +
      path(selected)
        .map((k) => esc(title(k)))
        .join(' › ') +
      '</p>';
    const row = (key: string, sign: string, sub: string) =>
      '<button class="row" data-key="' +
      esc(key) +
      '">' +
      sign +
      '<span>' +
      esc(title(key)) +
      '</span><em>' +
      esc(sub) +
      '</em></button>';
    const container = box?.id || n!.box;
    const children = keys.filter((k) => boxes.get(k)?.parent === selected || nodes.get(k)?.box === selected);
    const analyze = n
      ? '<button id="impact" aria-pressed="' +
        !!analysis +
        '">' +
        (analysis ? t('Exit impact view', '영향 분석 종료') : t('Check impact', '영향 범위 보기')) +
        '</button>'
      : '';
    function impactRows() {
      if (!analysis) return '';
      const entries = [...analysis.distance];
      return (
        '<p class="estimate">' +
        t(
          'Potential impact from mapped dependencies. No live traffic or failover data.',
          '기록된 연결에 따른 예상 범위입니다. 실제 통신과 장애 조치는 반영하지 않습니다.',
        ) +
        '</p>' +
        [true, false]
          .map((first) => {
            const items = entries.filter(([, depth]) => (depth === 1) === first);
            return (
              '<div class="affected ' +
              (first ? 'direct' : 'indirect') +
              '"><small>' +
              (first ? t('DIRECT', '직접 영향') : t('INDIRECT', '간접 영향')) +
              ' · ' +
              items.length +
              '</small>' +
              items
                .map(([k, depth]) => {
                  const e = analysis!.via.get(k)!;
                  return (
                    '<div>' +
                    row(k, '', depth + ' · ' + e.kind) +
                    '<p>' +
                    esc(title(e.from)) +
                    ' → ' +
                    esc(title(e.to)) +
                    '</p></div>'
                  );
                })
                .join('') +
              '</div>'
            );
          })
          .join('') +
        (!entries.length
          ? '<p>' +
            t('No dependent resources found in this map.', '이 지도에서 의존 리소스를 찾지 못했습니다.') +
            '</p>'
          : '')
      );
    }
    info.innerHTML =
      intro +
      analyze +
      (analysis
        ? impactRows()
        : box
          ? children.map((k) => row(k, '›', nodes.get(k)?.kind ?? boxes.get(k)!.kind)).join('')
          : (live ? '<div id="livepeers"></div>' : '') +
            '<small>' +
            (live ? t('CONFIGURED', '설정된 연결') : t('CONNECTIONS', '연결')) +
            ' · ' +
            list.length +
            '</small>' +
            list
              .map((e) => row(e.from === selected ? e.to : e.from, e.from === selected ? '↗' : '↙', e.kind))
              .join('') +
            (list.length
              ? '<details><summary>' +
                t('Connection evidence', '연결 근거') +
                '</summary>' +
                groupByLevel(list)
                  .map(
                    (g) =>
                      '<div class="evg ev-' +
                      g.level +
                      '"><span class="evl">' +
                      esc(LEVEL_LABEL[g.level][ko ? 'ko' : 'en']) +
                      '</span> <small>' +
                      g.edges.length +
                      '</small>' +
                      g.edges
                        .map(
                          (e) =>
                            '<p>' +
                            esc(title(e.from)) +
                            ' → ' +
                            esc(title(e.to)) +
                            '<br>' +
                            esc(REASON_TEXT[gradeEdge(e).reason][ko ? 'ko' : 'en']) +
                            '<br>' +
                            esc(describe(e)) +
                            '</p>',
                        )
                        .join('') +
                      '</div>',
                  )
                  .join('') +
                '</details>'
              : '')) +
      '<button class="inside" data-enter="' +
      esc(container) +
      '">' +
      t('Enter', '들어가기') +
      ' · ' +
      esc(title(container)) +
      '</button>';
    $('dismiss').onclick = clear;
    liveUI();
    if (n)
      $('impact').onclick = () => {
        if (analysis) {
          choose(selected);
          return;
        }
        analysis = impact(selected);
        for (const [k, edge] of analysis.via) affectedEdges.set(edge, analysis.distance.get(k)!);
        scope = '';
        wires = true;
        arrange();
        highlight();
        fitImpact();
        ui();
        info.scrollTop = 0;
      };
  }
  function clear() {
    stop();
    selected = '';
    highlight();
    ui();
  }
  for (const k of keys) {
    const el = document.createElement('button');
    el.tabIndex = -1;
    el.textContent = name(k);
    el.dataset.key = k;
    el.title = title(k);
    el.hidden = true;
    $('labels').append(el);
    tags.set(k, el);
  }
  function labels() {
    const w = canvas.clientWidth,
      h = canvas.clientHeight;

    const priority = (k: string) =>
      k === selected
        ? 10
        : k === hover
          ? 9
          : analysis?.distance.has(k)
            ? 8.5
            : neighbors.has(k)
              ? 8
              : rooms.has(k)
                ? 7.5
                : roots.some((r) => r.id === k)
                  ? 7
                  : boxes.has(k)
                    ? 6
                    : Math.min(5, degrees.get(k)!);
    const occupied = [$('bread'), $('info'), $('places'), $('dock'), $('trip'), $('livebar')]
      .filter((el) => !el.hidden)
      .map((el) => {
        const r = el.getBoundingClientRect(),
          top = canvas.getBoundingClientRect().top;
        return { l: r.left, t: r.top - top, r: r.right, b: r.bottom - top };
      });
    for (const { badge, c } of bundles) {
      badge.hidden = true;
      if (detailLevel > 1 || analysis || !c.pipe.visible || selected || riding) continue;
      const p = c.curve.getPointAt(0.5).project(camera);
      const x = ((1 + p.x) * w) / 2,
        y = ((1 - p.y) * h) / 2;
      if (Math.abs(p.z) > 1 || x < 20 || x > w - 20 || y < 30 || y > h - 30) continue;
      if (occupied.some((o) => o.l < x + 15 && o.r > x - 15 && o.t < y + 10 && o.b > y - 10)) continue;
      badge.hidden = false;
      badge.style.left = x + 'px';
      badge.style.top = y + 'px';
      occupied.push({ l: x - 15, r: x + 15, t: y - 10, b: y + 10 });
    }
    for (const key of [...keys].sort((a, b) => priority(b) - priority(a))) {
      const el = tags.get(key)!;
      const depth = analysis?.distance.get(key);
      const b = boxes.get(key);
      const allowed = b
        ? !b.parent || (detailLevel >= 1 && b.kind !== 'cluster') || detailLevel >= 2
        : detailLevel === 3 || (detailLevel === 2 && (degrees.get(key)! > 0 || nodes.size < 50));
      const box = floors.get(key),
        important = key === selected || key === hover;
      if (
        !belongs(key) ||
        key === scope ||
        (!important && !depth && !neighbors.has(key) && !allowed) ||
        (!!analysis && !important && !depth) ||
        (!important && riding && key !== journey[leg]?.to)
      ) {
        el.hidden = true;
        continue;
      }
      const p = point(key);
      if (box) {
        if (!box.level) {
          p.x += box.w * 0.28;
          p.z += box.d * 0.43;
          p.y += 0.42;
        } else {
          p.x -= box.w * 0.27;
          p.z -= box.d * 0.37;
          p.y += rooms.has(key) ? ceiling(key, spread) : 0.66;
        }
      }
      p.project(camera);
      const x = ((p.x + 1) * w) / 2,
        y = ((1 - p.y) * h) / 2 - 4;
      const half = Math.min(108, el.textContent!.length * 3.75 + 12);
      const rect = { l: x - half, t: y - 25, r: x + half, b: y + 2 };
      if (
        Math.abs(p.z) > 1 ||
        rect.l < 0 ||
        rect.r > w ||
        y < 26 ||
        y > h ||
        occupied.some((o) => o.l < rect.r && rect.l < o.r && o.t < rect.b && rect.t < o.b)
      ) {
        el.hidden = true;
        continue;
      }
      el.hidden = false;
      el.className = depth ? (depth === 1 ? 'direct' : 'indirect') : important ? 'hot' : box ? 'place' : '';
      el.style.left = x + 'px';
      el.style.top = y + 'px';
      occupied.push(rect);
    }
  }
  const ray = new T.Raycaster();
  function hit(ev: PointerEvent | MouseEvent) {
    const r = canvas.getBoundingClientRect();
    ray.setFromCamera(
      new T.Vector2((2 * (ev.clientX - r.left)) / r.width - 1, 1 - (2 * (ev.clientY - r.top)) / r.height),
      camera,
    );
    return (
      ray.intersectObjects(pickers, false).find((x) => belongs(x.object.userData.key))?.object.userData.key ?? ''
    );
  }
  let startX = 0,
    startY = 0;
  controls.addEventListener('start', () => {
    flight = null;
    if (riding) {
      clear();
    }
  });
  canvas.onpointerdown = (e) => {
    startX = e.clientX;
    startY = e.clientY;
  };
  canvas.onpointermove = (e) => {
    if (e.buttons || riding) return;
    const k = hit(e);
    if (k !== hover) {
      hover = k;
      highlight();
      canvas.style.cursor = k ? 'pointer' : 'grab';
    }
  };
  canvas.onpointerleave = () => {
    hover = '';
    highlight();
  };
  let lastBox = '',
    lastTime = 0;
  canvas.onclick = (e) => {
    if (e.detail === 2 && lastBox && performance.now() - lastTime < 600) {
      enter(lastBox);
      lastBox = '';
      return;
    }

    if (Math.hypot(e.clientX - startX, e.clientY - startY) > 5) return;
    const k = hit(e);
    lastBox = boxes.has(k) ? k : '';
    lastTime = performance.now();
    if (!k) {
      clear();
      return;
    }
    if (k === selected && boxes.has(k)) enter(k);
    else choose(k);
  };
  document.addEventListener('click', (e) => {
    const el = (e.target as HTMLElement).closest('button');
    if (el?.dataset.enter !== undefined) enter(el.dataset.enter);
    if (el?.dataset.key) {
      if (el.dataset.key === selected && boxes.has(selected)) enter(selected);
      else choose(el.dataset.key);
    }
    if (!(e.target as HTMLElement).closest('#search')) clearSearch();
  });
  function clearSearch() {
    search.value = '';
    $('hits').hidden = true;
    search.blur();
  }
  const search = $('search') as HTMLInputElement;
  search.oninput = () => {
    const q = search.value.trim().toLowerCase();
    const found = keys
      .filter((k) => [title(k), name(k), nodes.get(k)?.kind].join(' ').toLowerCase().includes(q))
      .slice(0, 12);
    $('hits').hidden = !q;
    $('hits').innerHTML =
      found
        .map(
          (k) =>
            '<button data-key="' +
            esc(k) +
            '"><span>' +
            esc(title(k)) +
            '</span><em>' +
            esc(name(path(k)[0])) +
            '</em></button>',
        )
        .join('') || t('No matches', '검색 결과 없음');
  };
  const held = new Set<string>();
  const movement = ['KeyW', 'KeyA', 'KeyS', 'KeyD', 'KeyQ', 'KeyE'];
  window.addEventListener('blur', () => held.clear());
  document.addEventListener('keyup', (e) => held.delete(e.code));
  function navigate(dt: number) {
    const stride = (a: string, b: string) => Number(held.has(a)) - Number(held.has(b));
    const forward = camera.getWorldDirection(v()).setY(0).normalize();
    const right = forward.clone().cross(camera.up);
    const offset = forward
      .multiplyScalar(stride('KeyW', 'KeyS'))
      .addScaledVector(right, stride('KeyD', 'KeyA'))
      .setY(stride('KeyE', 'KeyQ'));
    offset.normalize().multiplyScalar(dt * 0.001 * Math.max(5, controls.getDistance() * 0.48));
    offset.y = Math.max(offset.y, 0.8 - camera.position.y);
    controls.target.add(offset);
    camera.position.add(offset);
  }
  document.onkeydown = (e) => {
    if (e.target !== search && movement.includes(e.code) && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      if (riding) clear();
      flight = null;
      held.add(e.code);
      return;
    }
    if (e.key === 'Escape') {
      if (!$('hits').hidden || document.activeElement === search) {
        clearSearch();
        return;
      }
      if (selected || riding) clear();
      else enter(boxes.get(scope)?.parent ?? '');
    } else if (e.target === search) {
      if (e.key === 'Enter' && !$('hits').hidden) $('hits').querySelector('button')?.click();
    } else if (e.key === '/') {
      e.preventDefault();
      search.focus();
    }
  };

  $('lang').onclick = () => {
    toggleLang();
    ko = currentLang() === 'ko';
    leg = -1;
    refreshLevel();
    ui();
  };
  $('theme').onclick = () => {
    light = !light;
    paint();
    arrange();
    highlight();
    ui();
  };
  $('home').onclick = () => enter('');
  $('explode').onclick = () => {
    stop();
    selected = '';
    goal = 1 - goal;
    fit();
    highlight();
    ui();
  };
  $('wires').onclick = () => {
    wires = !wires;
    highlight();
    ui();
  };
  $('ride').onclick = tour;
  function zoom(factor: number) {
    stop();
    highlight();
    ui();
    move(
      controls.target.clone(),
      controls.target.clone().addScaledVector(direction(), controls.target.distanceTo(camera.position) * factor),
    );
  }
  $('plus').onclick = () => zoom(0.78);
  $('minus').onclick = () => zoom(1.28);
  $('map').onclick = () => {
    if (scope) back.set('box', scope);
    else back.delete('box');
    if (nodes.has(selected)) back.set('sel', selected);
    else back.delete('sel');
    location.assign('../#' + back.toString());
  };
  paint();
  resize();
  const initial = new URLSearchParams(location.search).get('focus');
  const vpc = [...boxes.values()].find((box) => box.kind === 'vpc');
  const initialBox = params.get('box') ?? '';
  enter(boxes.has(initialBox) ? initialBox : initial === 'vpc' && vpc ? vpc.id : '', true);
  const initialNode = params.get('sel') ?? '';
  if (nodes.has(initialNode)) {
    choose(initialNode);
    if (params.get('impact') === '1') $('impact').click();
  }
  new ResizeObserver(resize).observe(canvas);
  $('loading').hidden = true;
  const cuts = new Map<string, number>();
  let last = 0,
    faded = 0;
  function render(now: number) {
    requestAnimationFrame(render);
    if (document.hidden) return;
    const delta = Math.min(60, now - last);
    last = now;
    if (spread !== goal) {
      spread = reduce ? goal : T.MathUtils.damp(spread, goal, 7, delta / 1000);
      if (Math.abs(spread - goal) < 0.004) spread = goal;
      arrange();
      dirty = true;
    }
    if (held.size) navigate(delta);
    if (riding) tickRide(now, delta);
    if (flight) {
      const k = T.MathUtils.smoothstep(now - flight.time, 0, 850);
      controls.target.lerpVectors(flight.from, flight.target, k);
      camera.position.lerpVectors(flight.eye, flight.end, k);
      if (k >= 1) flight = null;
    }
    controls.update();
    density();
    // Fading needs a few frames a second, not all of them.
    if (observed.size && now - faded > 250) {
      faded = now;
      fadeObserved();
    }
    for (const [id, r] of rooms) {
      const prev = cuts.get(id) ?? 0;
      const target = id === scope ? 1 : 0;
      if (prev === target) continue;
      const k =
        reduce || Math.abs(target - prev) < 0.005 ? target : T.MathUtils.damp(prev, target, 8, delta / 1000);
      cuts.set(id, k);
      r.open(k);
      dirty = true;
    }
    const active = cables.some((c) => c.pulse.visible);
    if (!dirty && !active && !flight && !riding) return;
    for (const { pulse, curve } of cables)
      if (pulse.visible)
        pulse.position.copy(
          curve.getPointAt(
            riding ? T.MathUtils.smoothstep((now - started) / 3900 - leg, 0.1, 0.88) : (now % 2400) / 2400,
          ),
        );
    gl.render(scene, camera);
    if (dirty) labels();
    dirty = false;
  }
  requestAnimationFrame(render);
}
start().catch((error) => {
  console.error(error);
  text(
    'loading',
    t(
      'Could not load World. Check WebGL 2 and the demo files.',
      'World를 열지 못했습니다. WebGL 2와 데모 파일을 확인하세요.',
    ),
  );
});
