import { CatmullRomCurve3, Vector3 } from 'three';

export interface Footprint {
  x: number;
  z: number;
  w: number;
  d: number;
}

export function gate(box: Footprint, destination: Vector3, y: number) {
  const dx = destination.x - box.x,
    dz = destination.z - box.z;
  const scale = Math.max((Math.abs(dx) * 2) / box.w, (Math.abs(dz) * 2) / box.d);
  if (scale === 0) return new Vector3(box.x + box.w / 2, y, box.z);
  return new Vector3(box.x + dx / scale, y, box.z + dz / scale);
}

// Shared bays route at floor level. Between rooms use a raised trunk
// with a port at either boundary. Inter-account trunks arch above roofs.
export function conduit(
  a: Vector3,
  b: Vector3,
  from: Footprint,
  to: Footprint,
  y: number,
  across: boolean,
  lane: number,
) {
  if (from === to) {
    const edge = y + 0.22 + lane * 0.14;
    const p = a.clone().setY(edge),
      q = b.clone().setY(edge);
    if (p.distanceTo(q) < 0.01) {
      return [
        a,
        p.clone().add(new Vector3(2, 0, 0)),
        p.clone().add(new Vector3(2, 0, 2)),
        p.clone().add(new Vector3(0, 0, 2)),
        b,
      ];
    }
    const side = Math.abs(p.x - q.x) > Math.abs(p.z - q.z) ? 'z' : 'x';
    p[side] += 1.58;
    q[side] += 1.58;
    return [a, p, p.clone().lerp(q, 0.5), q, b];
  }
  const h = y + (across ? 3 : 1.1) + lane * 0.32;
  const start = gate(from, b, h),
    end = gate(to, a, h);
  const mid = start.clone().lerp(end, 0.5);
  if (across) mid.y += Math.min(6, start.distanceTo(end) * 0.1);
  return [a, start, mid, end, b];
}

export function updatePath(curve: CatmullRomCurve3, points: Vector3[]) {
  curve.points = points;
  curve.updateArcLengths();
}
