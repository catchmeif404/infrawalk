import * as T from 'three';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { mergeGeometries, mergeVertices } from 'three/addons/utils/BufferGeometryUtils.js';
import { hardware, type Theme } from './theme.ts';
import type { Info } from './types.ts';

export const iconKinds = [
  'service',
  'website',
  'database',
  'cache',
  'bucket',
  'load_balancer',
  'queue',
  'function',
  'dns_record',
  'instance',
  'nat',
  'role',
  'security_group',
  'cdn',
  'api_gateway',
  'secret',
  'workflow',
  'registry',
  'kv',
  'external',
  'resource',
  'subnet',
] as const;
export type IconKind = (typeof iconKinds)[number];

export function iconKind(info: Pick<Info, 'kind' | 'details'> & Partial<Pick<Info, 'title'>>): IconKind {
  const { kind, details } = info;
  if (kind === 'external') {
    const provider = details.find((d) => d.label === 'provider')?.value.toLowerCase();
    if (provider === 'github-actions' || (provider === 'github' && info.title?.toLowerCase() === 'github actions')) return 'workflow';
    if (provider === 'registry') return 'registry';
  }
  if (kind === 'resource' || kind === 'database') {
    const type = details.find((d) => d.label === 'type')?.value.toLowerCase();
    if (type === 'cloudfront:distribution') return 'cdn';
    if (type === 'apigateway:restapis' || type === 'apigateway:apis') return 'api_gateway';
    if (type === 'secretsmanager:secret' || type === 'ssm:parameter') return 'secret';
    if (type === 'ecr:repository') return 'registry';
    if (details.some((d) => d.label === 'platform' && d.value === 'dynamodb')) return 'kv';
  }
  return iconKinds.find((k) => k === kind) ?? 'resource';
}

// All models share a ground origin, vertex colors and one draw call.
// At map scale skip tiny features and reduce curved surfaces.
export function sculpt(kind: IconKind, theme: Theme, compact = false, removed = false) {
  const { white, navy, metal, mint } = hardware;
  const body = removed ? theme.change.removed : (theme.node[kind] ?? theme.fallback);
  const deep = new T.Color(body).multiplyScalar(0.42);
  const pale = new T.Color(body).lerp(new T.Color(white), 0.36);
  const round = compact ? 12 : 36,
    segments = compact ? 4 : 8;
  const parts: T.BufferGeometry[] = [];
  type Paint = T.ColorRepresentation;
  function piece(geo: T.BufferGeometry, color: Paint, x: number, y: number, z: number, rx = 0, ry = 0, rz = 0) {
    if (geo.index) geo = geo.toNonIndexed();
    geo.deleteAttribute('uv');
    geo.clearGroups();
    geo.applyMatrix4(new T.Matrix4().makeRotationFromEuler(new T.Euler(rx, ry, rz, 'YXZ'))).translate(x, y, z);
    const colors = new Float32Array(geo.attributes.position.count * 3);
    const rgb = new T.Color(color);
    for (let i = 0; i < colors.length; i += 3) rgb.toArray(colors, i);
    geo.setAttribute('color', new T.BufferAttribute(colors, 3));
    parts.push(geo);
  }
  function box(x: number, y: number, z: number, w: number, h: number, d: number, c: Paint, r = 0.04, ry = 0, rz = 0) {
    piece(
      compact || Math.min(w, h, d) < 0.055 ? new T.BoxGeometry(w, h, d) : new RoundedBoxGeometry(w, h, d, 1, r),
      c,
      x,
      y,
      z,
      0,
      ry,
      rz,
    );
  }
  function disk(y: number, r: number, h: number, c: Paint, bottom = r) {
    piece(new T.CylinderGeometry(r, bottom, h, round), c, 0, y, 0);
  }
  function ring(y: number, r: number, w: number, c: Paint) {
    piece(new T.TorusGeometry(r, w, segments, round), c, 0, y, 0, Math.PI / 2);
  }
  function dot(x: number, y: number, z: number, r: number, c: Paint) {
    piece(new T.SphereGeometry(r, compact ? 8 : 20, compact ? 5 : 14), c, x, y, z);
  }
  function pipe(points: number[][], r: number, color: Paint) {
    const curve = new T.CatmullRomCurve3(points.map((p) => new T.Vector3(...p)));
    piece(new T.TubeGeometry(curve, Math.max(2, points.length * 4), r, segments, false), color, 0, 0, 0);
  }
  function profile(
    points: number[][],
    depth: number,
    c: Paint,
    x: number,
    y: number,
    z: number,
    rx: number,
    ry: number,
    bevel = 0.025,
  ) {
    const s = new T.Shape(points.map(([a, b]) => new T.Vector2(a, b)));
    s.closePath();
    piece(
      new T.ExtrudeGeometry(s, { depth, bevelSize: bevel, bevelThickness: bevel, bevelSegments: 2 }).translate(
        0,
        0,
        -depth / 2,
      ),
      c,
      x,
      y,
      z,
      rx,
      ry,
    );
  }
  function bolt(s: number, d: number, c: Paint, y: number, rx = 0, ry = Math.PI / 4) {
    profile(
      [
        [0.16, 0.56],
        [-0.34, -0.05],
        [-0.06, -0.05],
        [-0.17, -0.56],
        [0.35, 0.1],
        [0.06, 0.1],
      ].map(([x, y]) => [x * s, y * s]),
      d,
      c,
      0,
      y,
      0,
      rx,
      ry,
    );
  }
  const models: Record<IconKind, () => void> = {
    website() {
      box(0, 0.24, 0, 0.85, 0.12, 0.62, deep);
      box(0, 0.45, 0, 0.34, 0.4, 0.24, body);
      box(0, 0.98, 0, 1.56, 1.14, 0.22, deep, 0.09);
      box(0, 0.92, 0.11, 1.38, 0.85, 0.045, white);
      box(0, 1.40, 0.11, 1.38, 0.155, 0.055, body);
      for (const x of [-0.57, -0.445, -0.32]) dot(x, 1.40, 0.142, 0.036, white);
      box(-0.31, 0.92, 0.145, 0.56, 0.59, 0.03, body);
      for (const y of [1.16, 1.01, 0.86]) box(0.34, y, 0.145, 0.48, 0.068, 0.03, metal);
      box(0.26, 0.67, 0.145, 0.32, 0.12, 0.03, deep);
    },
    service() {
      for (let i = 0; i < 3; i++) {
        const y = 0.345 + i * 0.375;
        box(0, y - 0.128, 0, 1.22, 0.14, 1.11, navy, 0.055);
        box(0, y, 0, 1.33, 0.325, 1.18, [deep, body, body][i], 0.072);
        box(0, y, 0.587, 1.12, 0.194, 0.045, navy, 0.034);
        if (!compact) for (let j = 0; j < 5; j++) box(-0.443 + j * 0.083, y, 0.612, 0.033, 0.096, 0.015, metal, 0.008);
        box(0.32, y, 0.616, 0.19, 0.047, 0.018, white);
        if (!compact) dot(0.46, y, 0.618, 0.033, mint);
        if (!compact) for (let j = 0; j < 4; j++) box(0.665, y, 0.25 - j * 0.14, 0.014, 0.14, 0.055, deep);
      }
      for (let i = -1; i <= 1; i++) box(i * 0.14, 1.26, 0, 0.065, 0.012, 0.52, deep, 0.005);
    },
    database() {
      disk(0.68, 0.58, 1.02, deep);
      for (let i = 0; i < 3; i++) {
        const y = 0.35 + i * 0.375;
        disk(y, 0.655, 0.298, body);
        if (!compact) ring(y - 0.135, 0.62, 0.033, deep);
        if (!compact) ring(y + 0.13, 0.625, 0.033, pale);
        disk(y - 0.165, 0.61, 0.026, pale);
        if (!compact) for (let j = 0; j < 2; j++) dot(0.085 * j, y, 0.65, 0.026, white);
      }
      disk(1.25, 0.62, 0.03, body);
      ring(1.266, 0.51, 0.014, pale);
      disk(1.268, 0.43, 0.012, deep);
    },
    cache() {
      for (let i = 0; i < 3; i++) {
        let y = 0.3 + i * 0.265;
        box(0, y - 0.07, 0, 1.07, 0.18, 1.07, deep, 0.06);
        box(0, y, 0, 1.27, 0.2, 1.27, [deep, body, body][i], 0.075);
        for (let j = 0; j < 3; j++) box(-0.36 + 0.13 * j, y, 0.637, 0.065, 0.053, 0.017, white);
      }
      bolt(0.84, 0.035, white, 0.958, -Math.PI / 2);
    },
    bucket() {
      const gold = body;
      disk(0.228, 0.456, 0.1, deep, 0.44);
      piece(new T.CylinderGeometry(0.637, 0.456, 0.89, round, 1, true), gold, 0, 0.7, 0);
      disk(1.134, 0.61, 0.022, deep);
      ring(1.15, 0.635, 0.061, pale);
      ring(0.28, 0.457, 0.023, pale);
      const pts = [];
      for (let i = 0; i <= 12; i++) {
        const a = (i * Math.PI) / 12;
        pts.push([0.64 * Math.cos(a), 0.966 - 0.4 * Math.sin(a), 0.596 * Math.sin(a)]);
      }
      pipe(pts, 0.034, metal);
      box(0, 0.57, 0.596, 0.39, 0.12, 0.118, navy, 0.05);
      for (const x of [-0.613, 0.613]) dot(x, 0.96, 0, 0.078, white);
    },
    load_balancer() {
      const violet = body;
      disk(0.27, 0.635, 0.2, deep);
      disk(0.43, 0.694, 0.205, violet);
      ring(0.514, 0.647, 0.038, pale);
      const fork = [
        [-0.073, -0.515],
        [-0.073, -0.12],
        [-0.47, -0.12],
        [-0.47, 0.3],
        [-0.59, 0.3],
        [-0.395, 0.55],
        [-0.2, 0.3],
        [-0.32, 0.3],
        [-0.32, 0.02],
        [0.32, 0.02],
        [0.32, 0.3],
        [0.2, 0.3],
        [0.395, 0.55],
        [0.59, 0.3],
        [0.47, 0.3],
        [0.47, -0.12],
        [0.073, -0.12],
        [0.073, -0.515],
      ];
      profile(fork, 0.15, violet, 0, 1.01, 0, 0, Math.PI / 4);
      profile(fork, 0.014, white, 0.073, 1.01, 0.073, 0, Math.PI / 4, 0.008);
      ring(0.29, 0.643, 0.018, white);
    },
    queue() {
      box(0, 0.272, 0, 1.31, 0.19, 1.26, deep, 0.08);
      for (let i = 0; i < 3; i++) {
        const z = 0.42 - i * 0.42,
          y = 0.74 + i * 0.13;
        box(0, y, z, 1.1, 0.78, 0.16, [body, body, pale][i], 0.072);
        for (let sign of [-1, 1])
          box(sign * 0.235, y + 0.085, z + 0.083, 0.59, 0.06, 0.038, white, 0.016, 0, sign * 0.59);
      }
      for (const x of [-0.606, 0.606]) box(x, 0.475, 0, 0.119, 0.35, 1.25, pale, 0.045);
    },
    function() {
      box(0, 0.28, 0, 1.18, 0.23, 1.18, deep, 0.105);
      box(0, 0.394, 0, 0.92, 0.044, 0.92, deep, 0.02);
      bolt(1.1, 0.28, body, 0.976);
      profile(
        [
          [0.155, 0.46],
          [-0.22, -0.01],
          [0.01, -0.01],
          [-0.12, -0.43],
          [0.25, 0.065],
          [0.005, 0.065],
        ],
        0.02,
        pale,
        0.124,
        0.976,
        0.124,
        0,
        Math.PI / 4,
        0.012,
      );
    },
    dns_record() {
      dot(0, 0.85, 0, 0.647, body);
      for (let i = 0; i < 3; i++)
        piece(new T.TorusGeometry(0.652, 0.019, 6, 40), pale, 0, 0.85, 0, 0, (i * Math.PI) / 3);
      for (const y of [-0.31, 0, 0.31]) ring(0.85 + y, Math.sqrt(0.652 ** 2 - y * y), 0.019, pale);
      piece(new T.TorusGeometry(0.838, 0.033, segments, round), deep, 0, 0.85, 0, 1.16, 0.3, 0.05);
      dot(0.838 * Math.cos(0.3), 0.85, -0.838 * Math.sin(0.3), 0.107, pale);
    },
    instance() {
      box(0, 0.823, 0, 0.96, 1.29, 1.04, body, 0.11);
      box(0, 0.836, 0.515, 0.79, 1.09, 0.085, navy, 0.043);
      for (const y of [1.21, 1.01]) {
        box(0, y, 0.557, 0.67, 0.156, 0.043, metal, 0.02);
        box(-0.055, y, 0.581, 0.42, 0.03, 0.015, navy);
        dot(0.245, y, 0.587, 0.027, mint);
      }
      for (let i = 0; i < 5; i++) box(0, 0.42 + i * 0.085, 0.558, 0.54, 0.029, 0.02, body);
      if (!compact) for (let j = 0; j < 5; j++) box(0.48, 0.68, -0.26 + j * 0.13, 0.012, 0.56, 0.055, deep);
    },
    nat() {
      box(0, 0.42, 0, 1.41, 0.46, 1.09, body, 0.095);
      box(0, 0.4, 0.546, 1.23, 0.258, 0.05, navy);
      for (let i = -2; i <= 2; i++) {
        box(i * 0.228, 0.4, 0.574, 0.166, 0.146, 0.017, metal);
        box(i * 0.228, 0.408, 0.587, 0.134, 0.088, 0.015, navy);
      }
      for (const sign of [-1, 1]) {
        const arrow = [
          [0.54, 0],
          [0.26, 0.174],
          [0.26, 0.067],
          [-0.47, 0.067],
          [-0.47, -0.067],
          [0.26, -0.067],
          [0.26, -0.174],
        ];
        profile(arrow, 0.052, white, 0, 0.68, sign * 0.194, -Math.PI / 2, sign === 1 ? 0 : Math.PI, 0.013);
      }
    },
    role() {
      disk(0.285, 0.56, 0.214, deep);
      ring(0.39, 0.491, 0.035, body);
      piece(new T.TorusGeometry(0.294, 0.097, segments, round), body, -0.25, 1.19, 0.19, 0, Math.PI / 4);
      box(0.135, 0.69, -0.135, 0.178, 0.889, 0.156, body, 0.045, Math.PI / 4, 0.81);
      for (let i = 0; i < 2; i++)
        box(0.15 + i * 0.104, 0.5 - i * 0.133, -0.15 - i * 0.104, 0.28, 0.127, 0.16, body, 0.025, Math.PI / 4, 0.81);
    },
    security_group() {
      const shield = [
        [0, 0.68],
        [0.62, 0.462],
        [0.56, -0.16],
        [0.41, -0.41],
        [0, -0.693],
        [-0.41, -0.41],
        [-0.56, -0.16],
        [-0.62, 0.462],
      ];
      profile(shield, 0.18, deep, 0, 0.88, 0, 0, Math.PI / 4);
      profile(
        shield.map(([x, y]) => [x * 0.88, y * 0.88]),
        0.048,
        body,
        0.096,
        0.88,
        0.096,
        0,
        Math.PI / 4,
      );
      profile(
        [
          [-0.36, 0.02],
          [-0.26, 0.12],
          [-0.082, -0.061],
          [0.27, 0.28],
          [0.36, 0.18],
          [-0.08, -0.276],
        ],
        0.038,
        white,
        0.14,
        0.89,
        0.14,
        0,
        Math.PI / 4,
        0.01,
      );
    },
    cdn() {
      const vertices = [
        [0, 0.62, -0.56],
        [-0.57, 0.62, 0.39],
        [0.57, 0.62, 0.39],
      ];
      for (const [x, y, z] of vertices) {
        box(x, 0.39, z, 0.364, 0.421, 0.364, deep, 0.069);
        box(x, y, z, 0.4, 0.126, 0.4, body, 0.042);
        pipe(
          [
            [x, y, z],
            [0, 1.08, 0],
          ],
          0.04,
          deep,
        );
        dot(x, y + 0.05, z, 0.081, white);
      }
      dot(0, 1.13, 0, 0.373, body);
      ring(1.13, 0.38, 0.028, white);
      piece(new T.TorusGeometry(0.38, 0.023, segments, round), white, 0, 1.13, 0, 0, Math.PI / 4);
    },
    api_gateway() {
      box(0, 0.27, 0, 1.36, 0.21, 1.04, deep);
      for (const sign of [-1, 1]) {
        box(sign * 0.49, 0.85, 0, 0.269, 1.13, 0.65, body, 0.065);
        box(sign * 0.49, 1.08, 0.33, 0.13, 0.062, 0.025, white);
        box(sign * 0.49, 0.58, 0.33, 0.132, 0.22, 0.022, deep);
      }
      box(0, 1.36, 0, 1.262, 0.196, 0.652, body, 0.064);
      profile(
        [
          [-0.11, 0.5],
          [-0.11, -0.18],
          [-0.25, -0.18],
          [0, -0.52],
          [0.25, -0.18],
          [0.11, -0.18],
          [0.11, 0.5],
        ],
        0.136,
        white,
        0,
        0.794,
        0.185,
        -Math.PI / 2,
        0,
        0.015,
      );
    },
    secret() {
      const loop = [];
      for (let i = 0; i <= 12; i++)
        loop.push([0.355 * Math.cos((i * Math.PI) / 12), 1.002 + 0.397 * Math.sin((i * Math.PI) / 12), 0]);
      pipe(loop, 0.1, metal);
      box(0, 0.625, 0, 1.22, 0.87, 0.713, body, 0.13);
      box(0, 0.62, 0.359, 0.97, 0.63, 0.044, deep, 0.04);
      piece(new T.CylinderGeometry(0.125, 0.125, 0.043, round), white, 0, 0.7, 0.398, Math.PI / 2);
      box(0, 0.546, 0.398, 0.102, 0.24, 0.043, white);
    },
    workflow() {
      box(0, 0.853, 0, 1.426, 1.306, 0.275, navy, 0.115);
      box(0, 0.847, 0.139, 1.279, 1.151, 0.04, body, 0.04);
      const nodes = [
        [-0.377, 1.149],
        [0.377, 1.149],
        [0, 0.54],
      ];
      for (const [x, y] of nodes) {
        pipe(
          x === 0
            ? [
                [x, y, 0.19],
                [0, 0.843, 0.19],
              ]
            : [
                [x, y, 0.19],
                [x, 0.843, 0.19],
                [0, 0.843, 0.19],
              ],
          0.041,
          white,
        );
        piece(new T.CylinderGeometry(0.139, 0.139, 0.092, round), white, x, y, 0.221, Math.PI / 2);
        piece(new T.CylinderGeometry(0.071, 0.071, 0.036, round), deep, x, y, 0.272, Math.PI / 2);
      }
    },
    registry() {
      for (const [x, y] of [
        [-0.35, 0.491],
        [0.35, 0.491],
        [0, 1.123],
      ]) {
        box(x, y, 0, 0.652, 0.611, 1.064, body, 0.058);
        box(x, y, 0.535, 0.534, 0.492, 0.034, deep, 0.02);
        for (let j = -1; j <= 1; j++) box(x + j * 0.141, y, 0.56, 0.05, 0.362, 0.039, white);
        for (let j = -2; j <= 2; j++) box(x + 0.325, y, j * 0.173, 0.025, 0.434, 0.064, deep);
      }
    },
    kv() {
      box(0, 0.78, 0, 1.207, 1.2, 1.023, deep, 0.09);
      for (let i = 0; i < 3; i++) {
        const y = 0.409 + i * 0.362;
        box(0, y, 0.515, 1.076, 0.31, 0.18, body, 0.037);
        box(0, y, 0.638, 0.43, 0.073, 0.093, white, 0.024);
      }
    },
    external() {
      for (const [x, y, z, r] of [
        [-0.4, 0.69, 0.01, 0.385],
        [0.006, 0.932, 0, 0.502],
        [0.396, 0.66, -0.032, 0.351],
        [0.062, 0.602, 0.182, 0.388],
      ])
        dot(x, y, z, r, body);
      disk(0.236, 0.584, 0.12, deep);
    },
    resource() {
      box(0, 0.732, 0, 1.16, 1.109, 1.16, body, 0.089);
      box(0, 1.28, 0, 1.15, 0.035, 0.223, deep);
      box(0, 0.746, 0, 0.204, 1.124, 1.17, white);
      box(0.586, 0.585, 0.164, 0.033, 0.31, 0.46, navy);
      for (let j = 0; j < 2; j++) box(0.61, 0.53 + j * 0.108, 0.164, 0.016, 0.045, 0.288, white);
    },
    subnet() {
      box(0, 0.061, 0, 1.53, 0.122, 1.53, body, 0.053);
      for (let x of [-0.316, 0.316]) for (let z of [-0.316, 0.316]) box(x, 0.138, z, 0.546, 0.05, 0.546, theme.trim);
    },
  };
  if (kind !== 'subnet') {
    if (!compact) box(0, 0.061, 0, 1.63, 0.122, 1.63, theme.name === 'dark' ? navy : metal, 0.058);
    box(0, compact ? 0.088 : 0.125, 0, 1.69, compact ? 0.176 : 0.104, 1.69, theme.plinth, 0.052);
  }
  models[kind]();
  const geo = mergeVertices(mergeGeometries(parts)!);
  geo.computeBoundingBox();
  return geo;
}
