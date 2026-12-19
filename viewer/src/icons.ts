import * as THREE from 'three';
import { sculpt, type IconKind } from './sculpt.ts';
import type { Theme } from './theme';

export interface Icon {
  group: THREE.Group;
  materials: THREE.Material[];
  height: number;
  setCompact: (compact: boolean) => void;
}

const shapes = new Map<string, THREE.BufferGeometry>();

export function makeIcon(kind: IconKind, theme: Theme, removed: boolean, compact: boolean): Icon {
  function geometry(small: boolean) {
    const key = [kind, theme.name, removed, small].join('|');
    let geo = shapes.get(key);
    if (!geo) {
      geo = shared(sculpt(kind, theme, small, removed));
      shapes.set(key, geo);
    }
    return geo;
  }
  const group = new THREE.Group();
  const material = new THREE.MeshStandardMaterial({
    vertexColors: true,
    roughness: 0.42,
    metalness: 0.09,
    transparent: true,
  });
  material.userData.base = 1;
  const model = mesh(geometry(compact), material, 0, 0, 0);
  group.add(model);
  return {
    group,
    materials: [material],
    height: model.geometry.boundingBox!.max.y,
    setCompact(small) {
      model.geometry = geometry(small);
    },
  };
}

function mesh(geo: THREE.BufferGeometry, mat: THREE.Material, x = 0, y = 0, z = 0): THREE.Mesh {
  const m = new THREE.Mesh(geo, mat);
  m.position.set(x, y, z);
  m.castShadow = true;
  m.receiveShadow = true;
  return m;
}

const lightCore = shared(new THREE.SphereGeometry(0.11, 16, 12));
const lightHalo = shared(new THREE.SphereGeometry(0.22, 16, 12));

/** shared marks a geometry that many objects use, so it is never disposed. */
export function shared<T extends THREE.BufferGeometry>(geo: T): T {
  geo.userData.shared = true;
  return geo;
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
