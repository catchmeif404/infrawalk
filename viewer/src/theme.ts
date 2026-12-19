// Colors of the map, light (default) and dark. One palette per theme so the
// whole scene can be rebuilt when the reader switches.

export type ThemeName = 'light' | 'dark';

export interface BoxStyle { fill: string; edge: string; opacity: number; wall: number }

export interface Theme {
  name: ThemeName;
  background: string;
  grid: string;
  gridMajor: string;
  plinth: string;
  trim: string;
  box: Record<string, BoxStyle>;
  node: Record<string, string>;
  edge: Record<string, string>;
  health: { ok: string; failed: string; pending: string };
  change: { added: string; removed: string; moved: string };
  /** Slab colour of a box a target removes. */
  removedFill: string;
  /** Selection ring and the line drawn while connecting. */
  accent: string;
  /** Colour of a kind the palette does not name. */
  fallback: string;
  hemiSky: string;
  hemiGround: string;
  sun: number;
}

// One palette for resources and connections (docs/BRAND.md 4.3): ten hues of
// matched lightness, so a resource and its connections share a colour and no
// hue shouts over the others. Boxes stay neutral; colour belongs to content.
const PALETTE_LIGHT = {
  blue: '#2f6beb', teal: '#0e9f8e', rose: '#e0445e', amber: '#d98b06', violet: '#7c5cfa',
  orange: '#ea6a1a', lime: '#5e9e1e', cyan: '#0b8fb3', slate: '#64748b', magenta: '#c0399a',
};
const PALETTE_DARK: typeof PALETTE_LIGHT = {
  blue: '#5b8cff', teal: '#2dd4bf', rose: '#fb7185', amber: '#fbbf24', violet: '#a78bfa',
  orange: '#fb923c', lime: '#a3e635', cyan: '#22d3ee', slate: '#94a3b8', magenta: '#e879f9',
};

function nodes(p: typeof PALETTE_LIGHT, subnet: string): Record<string, string> {
  return {
    service: p.blue, website: p.cyan, instance: p.blue, database: p.teal, kv: p.teal, cache: p.rose, bucket: p.amber,
    load_balancer: p.violet, function: p.orange, queue: p.lime, dns_record: p.cyan, role: p.magenta,
    nat: p.slate, external: p.slate, resource: p.slate, subnet,
    security_group: p.teal, cdn: p.cyan, api_gateway: p.violet, secret: p.amber,
    workflow: p.magenta, registry: p.blue,
  };
}

function edges(p: typeof PALETTE_LIGHT): Record<string, string> {
  return {
    http: p.blue, sql: p.teal, kv: p.teal, cache: p.rose, s3: p.amber, storage: p.amber, queue: p.lime,
    dns: p.cyan, deploy: p.magenta, secret: p.violet, network_allow: p.slate, other: p.slate,
  };
}

// Boxes are a neutral staircase (docs/BRAND.md 4.2): the kind is told by the
// label's tag, not by a colour.
export const LIGHT: Theme = {
  name: 'light',
  background: '#f5f7fa',
  grid: '#d9dfe7',
  gridMajor: '#b9c3d0',
  plinth: '#e3e8ef',
  trim: '#ffffff',
  box: {
    account: { fill: '#ffffff', edge: '#1b2430', opacity: 0.96, wall: 0 },
    project: { fill: '#edf3fe', edge: '#2f6beb', opacity: 0.96, wall: 0 },
    vpc: { fill: '#edf3fe', edge: '#2f6beb', opacity: 0.95, wall: 1.6 },
    subnet: { fill: '#f1f4f8', edge: PALETTE_LIGHT.slate, opacity: 0.97, wall: 0.55 },
    public: { fill: '#f8fafd', edge: '#8a96a8', opacity: 0.97, wall: 0 },
    private: { fill: '#e9eef5', edge: '#8a96a8', opacity: 0.97, wall: 0 },
    cluster: { fill: '#ffffff', edge: '#3a4553', opacity: 0.98, wall: 0 },
    global: { fill: '#eef1f5', edge: '#aab3c0', opacity: 0.96, wall: 0 },
    outside: { fill: '#eef1f5', edge: '#aab3c0', opacity: 0.96, wall: 0 },
  },
  node: nodes(PALETTE_LIGHT, '#cbd3de'),
  edge: edges(PALETTE_LIGHT),
  health: { ok: '#16a34a', failed: '#dc2626', pending: '#d97706' },
  change: { added: '#ca8a04', removed: '#dc2626', moved: '#2f6beb' },
  removedFill: '#fde2e2',
  accent: '#2f6beb',
  fallback: PALETTE_LIGHT.slate,
  hemiSky: '#ffffff',
  hemiGround: '#cdd4de',
  sun: 2.1,
};

export const DARK: Theme = {
  ...LIGHT,
  name: 'dark',
  background: '#0f1620',
  grid: '#1f2a38',
  gridMajor: '#2d3b4e',
  plinth: '#263243',
  trim: '#e6ebf2',
  box: {
    account: { fill: '#151e2a', edge: '#8796aa', opacity: 0.95, wall: 0 },
    project: { fill: '#172235', edge: '#5b8cff', opacity: 0.95, wall: 0 },
    vpc: { fill: '#172235', edge: '#5b8cff', opacity: 0.93, wall: 1.6 },
    subnet: { fill: '#192536', edge: PALETTE_DARK.slate, opacity: 0.97, wall: 0.55 },
    public: { fill: '#18212d', edge: '#556275', opacity: 0.95, wall: 0 },
    private: { fill: '#141c27', edge: '#556275', opacity: 0.95, wall: 0 },
    cluster: { fill: '#1b2430', edge: '#9aa4b2', opacity: 0.97, wall: 0 },
    global: { fill: '#121a24', edge: '#3a4657', opacity: 0.95, wall: 0 },
    outside: { fill: '#121a24', edge: '#3a4657', opacity: 0.95, wall: 0 },
  },
  node: nodes(PALETTE_DARK, '#3a4657'),
  edge: edges(PALETTE_DARK),
  health: { ok: '#4ade80', failed: '#f87171', pending: '#fbbf24' },
  change: { added: '#facc15', removed: '#f87171', moved: '#5b8cff' },
  removedFill: '#3a1418',
  accent: '#5b8cff',
  fallback: PALETTE_DARK.slate,
  hemiSky: '#dbe4ff',
  hemiGround: '#1b2430',
  sun: 1.6,
};

const STORAGE_KEY = 'infrawalk.theme';

export function initialTheme(): Theme {
  const saved = localStorage.getItem(STORAGE_KEY);
  if (saved === 'dark') return DARK;
  if (saved === 'light') return LIGHT;
  return matchMedia('(prefers-color-scheme: dark)').matches ? DARK : LIGHT;
}

export function saveTheme(t: Theme): void {
  localStorage.setItem(STORAGE_KEY, t.name);
  document.documentElement.dataset.theme = t.name;
}

// Shared hardware details stay neutral across resource families.
export const hardware = {
  white: '#f4f8ff', navy: '#192942', metal: '#a8bddb', mint: '#63ffd2',
};
