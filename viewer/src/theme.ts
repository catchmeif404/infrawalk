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
  hemiSky: string;
  hemiGround: string;
  sun: number;
}

const nodeColors: Record<string, string> = {
  service: '#3b82f6',
  database: '#10b981',
  cache: '#e11d48',
  load_balancer: '#8b5cf6',
  function: '#f97316',
  bucket: '#eab308',
  dns_record: '#06b6d4',
  nat: '#64748b',
  role: '#d946ef',
  kv: '#14b8a6',
  queue: '#84cc16',
  external: '#94a3b8',
  resource: '#64748b',
  instance: '#1e40af',
  subnet: '#cbd5e1',
};

const edgeColors: Record<string, string> = {
  http: '#3b82f6', sql: '#10b981', cache: '#e11d48', s3: '#eab308', storage: '#eab308', kv: '#14b8a6',
  queue: '#84cc16', dns: '#06b6d4', deploy: '#d946ef', network_allow: '#ef4444', other: '#94a3b8',
};

export const LIGHT: Theme = {
  name: 'light',
  background: '#f6f7f9',
  grid: '#e5e8ee',
  gridMajor: '#d6dae2',
  plinth: '#e2e6ec',
  trim: '#f8fafc',
  box: {
    account: { fill: '#eef2ff', edge: '#6366f1', opacity: 0.9, wall: 0 },
    project: { fill: '#e6f7ef', edge: '#059669', opacity: 0.92, wall: 0 },
    vpc: { fill: '#e8f4fd', edge: '#0284c7', opacity: 0.9, wall: 2.0 },
    public: { fill: '#e7f8ec', edge: '#16a34a', opacity: 0.92, wall: 0 },
    private: { fill: '#f1edfd', edge: '#7c3aed', opacity: 0.92, wall: 0 },
    cluster: { fill: '#fdf4e3', edge: '#d97706', opacity: 0.95, wall: 0 },
    global: { fill: '#f1f3f6', edge: '#64748b', opacity: 0.92, wall: 0 },
    outside: { fill: '#f3f2f0', edge: '#78716c', opacity: 0.92, wall: 0 },
  },
  node: nodeColors,
  edge: edgeColors,
  health: { ok: '#22c55e', failed: '#ef4444', pending: '#f59e0b' },
  change: { added: '#f59e0b', removed: '#ef4444', moved: '#0ea5e9' },
  hemiSky: '#ffffff',
  hemiGround: '#c7ccd6',
  sun: 2.2,
};

export const DARK: Theme = {
  ...LIGHT,
  name: 'dark',
  background: '#0d1117',
  grid: '#161c25',
  gridMajor: '#1f2733',
  plinth: '#2a3341',
  trim: '#dbe4ee',
  box: {
    account: { fill: '#151b2e', edge: '#818cf8', opacity: 0.9, wall: 0 },
    project: { fill: '#0f241c', edge: '#34d399', opacity: 0.92, wall: 0 },
    vpc: { fill: '#0f2233', edge: '#38bdf8', opacity: 0.9, wall: 2.0 },
    public: { fill: '#0f2618', edge: '#4ade80', opacity: 0.92, wall: 0 },
    private: { fill: '#1c1730', edge: '#a78bfa', opacity: 0.92, wall: 0 },
    cluster: { fill: '#2a2111', edge: '#fbbf24', opacity: 0.95, wall: 0 },
    global: { fill: '#1a1f27', edge: '#94a3b8', opacity: 0.92, wall: 0 },
    outside: { fill: '#1d1d1f', edge: '#a8a29e', opacity: 0.92, wall: 0 },
  },
  hemiSky: '#dbe4ff',
  hemiGround: '#1e2430',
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
