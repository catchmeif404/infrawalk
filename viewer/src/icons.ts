// The icon set: one small, consistent model per resource kind, built from
// three.js geometry on a shared plinth. Every icon is about 1.7 units wide and
// sits on y = 0, so the layout can place them on a grid.

import * as THREE from 'three';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js';
import type { Theme } from './theme';

export interface Icon {
  group: THREE.Group;
  materials: THREE.Material[];
  height: number;
}

const PLINTH_H = 0.14;

function material(color: string, opacity = 1): THREE.MeshStandardMaterial {
  const m = new THREE.MeshStandardMaterial({ color, roughness: 0.62, metalness: 0.04, transparent: opacity < 1, opacity });
  m.userData.base = opacity;
  return m;
}

function mesh(geo: THREE.BufferGeometry, mat: THREE.Material, x = 0, y = 0, z = 0): THREE.Mesh {
  const m = new THREE.Mesh(geo, mat);
  m.position.set(x, y, z);
  m.castShadow = true;
  m.receiveShadow = true;
  return m;
}

function rbox(w: number, h: number, d: number, r = 0.08): THREE.BufferGeometry {
  return new RoundedBoxGeometry(w, h, d, 3, Math.min(r, w / 2, h / 2, d / 2));
}

function boltShape(): THREE.Shape {
  const s = new THREE.Shape();
  s.moveTo(0.1, 0.55);
  s.lineTo(-0.28, -0.02);
  s.lineTo(-0.02, -0.02);
  s.lineTo(-0.12, -0.55);
  s.lineTo(0.3, 0.08);
  s.lineTo(0.04, 0.08);
  s.closePath();
  return s;
}

function arrowShape(): THREE.Shape {
  const s = new THREE.Shape();
  s.moveTo(-0.35, -0.08);
  s.lineTo(0.12, -0.08);
  s.lineTo(0.12, -0.2);
  s.lineTo(0.38, 0);
  s.lineTo(0.12, 0.2);
  s.lineTo(0.12, 0.08);
  s.lineTo(-0.35, 0.08);
  s.closePath();
  return s;
}

const extrude = (shape: THREE.Shape, depth: number) =>
  new THREE.ExtrudeGeometry(shape, { depth, bevelEnabled: true, bevelThickness: 0.03, bevelSize: 0.03, bevelSegments: 2 });

/** makeIcon builds the model of kind in color; dim it through materials. */
// Big maps draw hundreds of icons, so each kind and colour is built once as
// a template whose parts are merged into one mesh per material, and every
// node gets a copy that shares the geometry. Only materials are per node (each
// node dims on its own). Shared geometry is never disposed.
const templates = new Map<string, Icon>();

export function makeIcon(kind: string, color: string, theme: Theme): Icon {
  const key = `${kind}|${color}|${theme.name}`;
  let t = templates.get(key);
  if (!t) {
    t = merged(buildIcon(kind, color, theme));
    templates.set(key, t);
  }
  const own = new Map<THREE.Material, THREE.Material>();
  const group = t.group.clone();
  group.traverse(o => {
    const m = o as THREE.Mesh;
    if (!m.isMesh) return;
    const shared = m.material as THREE.Material;
    let mine = own.get(shared);
    if (!mine) {
      mine = shared.clone();
      own.set(shared, mine);
    }
    m.material = mine;
  });
  return { group, materials: [...own.values()], height: t.height };
}

function merged(icon: Icon): Icon {
  icon.group.updateMatrixWorld(true);
  const byMat = new Map<THREE.Material, THREE.BufferGeometry[]>();
  icon.group.traverse(o => {
    const m = o as THREE.Mesh;
    if (!m.isMesh) return;
    let geo = m.geometry.clone().applyMatrix4(m.matrixWorld);
    if (geo.index) geo = geo.toNonIndexed();
    for (const name of Object.keys(geo.attributes)) if (!['position', 'normal', 'uv'].includes(name)) geo.deleteAttribute(name);
    geo.clearGroups();
    const mat = m.material as THREE.Material;
    byMat.set(mat, [...(byMat.get(mat) ?? []), geo]);
  });
  const group = new THREE.Group();
  for (const [mat, geos] of byMat) {
    const geo = mergeGeometries(geos, false) ?? geos[0];
    geo.userData.shared = true;
    group.add(mesh(geo, mat));
  }
  return { group, materials: [...byMat.keys()], height: icon.height };
}

const lightCore = shared(new THREE.SphereGeometry(0.11, 16, 12));
const lightHalo = shared(new THREE.SphereGeometry(0.22, 16, 12));

/** shared marks a geometry that many objects use, so it is never disposed. */
export function shared<T extends THREE.BufferGeometry>(geo: T): T {
  geo.userData.shared = true;
  return geo;
}

function buildIcon(kind: string, color: string, theme: Theme): Icon {
  const g = new THREE.Group();
  const body = material(color);
  const trim = material(theme.trim);
  const dark = material(new THREE.Color(color).multiplyScalar(0.72).getStyle());
  const plinth = material(theme.plinth);
  const mats: THREE.Material[] = [body, trim, dark, plinth];
  let top = PLINTH_H;

  if (kind !== 'subnet') g.add(mesh(rbox(1.7, PLINTH_H, 1.7, 0.06), plinth, 0, PLINTH_H / 2, 0));
  const y0 = PLINTH_H;

  switch (kind) {
    case 'service': {
      g.add(mesh(rbox(1.15, 0.95, 1.05, 0.12), body, 0, y0 + 0.475, 0));
      g.add(mesh(rbox(0.86, 0.62, 0.05, 0.03), dark, 0, y0 + 0.5, 0.53));
      for (let i = 0; i < 3; i++) g.add(mesh(rbox(0.62, 0.05, 0.03, 0.02), trim, 0, y0 + 0.34 + i * 0.16, 0.56));
      top = y0 + 0.95;
      break;
    }
    case 'database': {
      for (let i = 0; i < 3; i++) {
        g.add(mesh(new THREE.CylinderGeometry(0.6, 0.6, 0.28, 40), body, 0, y0 + 0.14 + i * 0.32, 0));
        if (i < 2) g.add(mesh(new THREE.CylinderGeometry(0.615, 0.615, 0.04, 40), trim, 0, y0 + 0.3 + i * 0.32, 0));
      }
      top = y0 + 0.92;
      break;
    }
    case 'cache': {
      g.add(mesh(new THREE.CylinderGeometry(0.66, 0.66, 0.38, 40), body, 0, y0 + 0.19, 0));
      g.add(mesh(new THREE.TorusGeometry(0.5, 0.05, 10, 40).rotateX(Math.PI / 2), trim, 0, y0 + 0.39, 0));
      const bolt = mesh(extrude(boltShape(), 0.14).translate(0, 0, -0.07).scale(0.75, 0.75, 0.75), trim, 0, y0 + 0.66, 0);
      bolt.rotation.y = Math.PI / 4;
      g.add(bolt);
      top = y0 + 1.0;
      break;
    }
    case 'load_balancer': {
      g.add(mesh(new THREE.CylinderGeometry(0.74, 0.74, 0.32, 6), body, 0, y0 + 0.16, 0));
      for (const a of [-0.55, 0, 0.55]) {
        const cone = mesh(new THREE.ConeGeometry(0.12, 0.34, 16), trim, Math.sin(a) * 0.45, y0 + 0.5, -Math.cos(a) * 0.1);
        cone.rotation.z = -a;
        g.add(cone);
      }
      top = y0 + 0.7;
      break;
    }
    case 'function': {
      g.add(mesh(rbox(1.0, 0.18, 1.0, 0.08), dark, 0, y0 + 0.09, 0));
      const bolt = mesh(extrude(boltShape(), 0.3).translate(0, 0, -0.15).scale(1.45, 1.45, 1.45), body, 0, y0 + 0.98, 0);
      bolt.rotation.y = Math.PI / 4; // face the isometric camera
      g.add(bolt);
      top = y0 + 1.8;
      break;
    }
    case 'bucket': {
      g.add(mesh(new THREE.CylinderGeometry(0.62, 0.46, 0.8, 36, 1, true), body, 0, y0 + 0.4, 0));
      g.add(mesh(new THREE.CylinderGeometry(0.46, 0.46, 0.04, 36), dark, 0, y0 + 0.02, 0));
      g.add(mesh(new THREE.TorusGeometry(0.62, 0.05, 10, 40).rotateX(Math.PI / 2), trim, 0, y0 + 0.8, 0));
      body.side = THREE.DoubleSide;
      top = y0 + 0.85;
      break;
    }
    case 'dns_record': {
      g.add(mesh(new THREE.SphereGeometry(0.5, 32, 20), body, 0, y0 + 0.55, 0));
      g.add(mesh(new THREE.TorusGeometry(0.52, 0.035, 8, 48).rotateX(Math.PI / 2), trim, 0, y0 + 0.55, 0));
      g.add(mesh(new THREE.TorusGeometry(0.52, 0.035, 8, 48), trim, 0, y0 + 0.55, 0));
      top = y0 + 1.05;
      break;
    }
    case 'nat': {
      g.add(mesh(rbox(1.1, 0.5, 0.95, 0.1), body, 0, y0 + 0.25, 0));
      const arrow = mesh(extrude(arrowShape(), 0.1).rotateX(-Math.PI / 2), trim, 0, y0 + 0.52, 0.05);
      arrow.rotation.y = -Math.PI / 4;
      g.add(arrow);
      top = y0 + 0.65;
      break;
    }
    case 'role': {
      const key = new THREE.Group();
      key.add(mesh(new THREE.TorusGeometry(0.24, 0.09, 12, 32), body, -0.3, 0, 0));
      key.add(mesh(rbox(0.62, 0.12, 0.12, 0.04), body, 0.18, 0, 0));
      key.add(mesh(rbox(0.08, 0.18, 0.12, 0.02), body, 0.32, -0.12, 0));
      key.add(mesh(rbox(0.08, 0.13, 0.12, 0.02), body, 0.44, -0.1, 0));
      key.position.y = y0 + 0.55;
      key.rotation.z = 0.5;
      g.add(key);
      g.add(mesh(new THREE.CylinderGeometry(0.06, 0.06, 0.4, 12), dark, -0.4, y0 + 0.2, 0));
      top = y0 + 0.9;
      break;
    }
    case 'kv': {
      for (let i = 0; i < 3; i++) {
        g.add(mesh(rbox(1.05, 0.24, 0.95, 0.06), body, 0, y0 + 0.13 + i * 0.27, 0));
        g.add(mesh(rbox(0.26, 0.05, 0.05, 0.02), trim, 0, y0 + 0.13 + i * 0.27, 0.49));
      }
      top = y0 + 0.82;
      break;
    }
    case 'queue': {
      g.add(mesh(rbox(1.4, 0.08, 0.5, 0.03), dark, 0, y0 + 0.04, 0));
      for (let i = 0; i < 3; i++) g.add(mesh(rbox(0.36, 0.36, 0.36, 0.07), body, -0.45 + i * 0.45, y0 + 0.26, 0));
      top = y0 + 0.5;
      break;
    }
    case 'instance': {
      // a tower server: a virtual machine, not a container service
      g.add(mesh(rbox(0.82, 1.2, 0.95, 0.1), body, 0, y0 + 0.6, 0));
      g.add(mesh(rbox(0.6, 0.9, 0.05, 0.03), dark, 0, y0 + 0.62, 0.48));
      for (let i = 0; i < 4; i++) g.add(mesh(rbox(0.44, 0.05, 0.03, 0.02), trim, 0, y0 + 0.34 + i * 0.18, 0.51));
      top = y0 + 1.2;
      break;
    }
    case 'resource': {
      // a parcel: listed by sync, not yet placed or explained
      g.add(mesh(rbox(0.95, 0.8, 0.95, 0.1), body, 0, y0 + 0.4, 0));
      g.add(mesh(rbox(0.98, 0.06, 0.24, 0.02), trim, 0, y0 + 0.81, 0));
      g.add(mesh(rbox(0.24, 0.06, 0.98, 0.02), trim, 0, y0 + 0.81, 0));
      top = y0 + 0.84;
      break;
    }
    case 'external': {
      for (const [x, y, r] of [[-0.32, 0.38, 0.3], [0.05, 0.5, 0.42], [0.4, 0.36, 0.3], [0, 0.3, 0.32]] as const) {
        g.add(mesh(new THREE.SphereGeometry(r, 24, 16), body, x, y0 + y, 0));
      }
      top = y0 + 0.95;
      break;
    }
    case 'subnet': {
      g.add(mesh(rbox(1.5, 0.08, 1.5, 0.05), body, 0, 0.04, 0));
      g.add(mesh(rbox(1.1, 0.02, 1.1, 0.02), trim, 0, 0.09, 0));
      top = 0.12;
      break;
    }
    default:
      g.add(mesh(rbox(0.9, 0.9, 0.9, 0.12), body, 0, y0 + 0.45, 0));
      top = y0 + 0.9;
  }
  return { group: g, materials: mats, height: top };
}

/** statusLight is a small glowing dot shown above an icon. */
export function statusLight(color: string): { group: THREE.Group; materials: THREE.Material[] } {
  const g = new THREE.Group();
  const core = new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 1 });
  core.userData.base = 1;
  const halo = new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.25, depthWrite: false });
  halo.userData.base = 0.25;
  g.add(new THREE.Mesh(lightCore, core));
  g.add(new THREE.Mesh(lightHalo, halo));
  return { group: g, materials: [core, halo] };
}
