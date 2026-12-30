// Mirrors internal/view (Go). The server builds these; the viewer only draws.

export type BoxKind = 'account' | 'project' | 'vpc' | 'subnet' | 'public' | 'private' | 'cluster' | 'global' | 'outside';
export type Change = '' | 'added' | 'removed' | 'moved';
export type Origin = 'observed' | 'named' | 'written';
export type Health = '' | 'ok' | 'failed' | 'pending';

export interface Detail { label: string; value: string }

export interface Rule {
  protocol: string;
  ports: string;
  from?: string;
  fromKey?: string;
  cidr?: string;
  description?: string;
}

export interface SecurityGroup { key: string; title: string; inbound: Rule[] | null }

export interface Credentials { taskRole?: string; executionRole?: string; secrets?: string[] }

export interface Info {
  key: string;
  kind: string;
  title: string;
  id?: string;
  origin: Origin;
  system?: string;
  details: Detail[];
  subnets?: string[];
  securityGroups?: SecurityGroup[];
  inbound?: Rule[];
  credentials?: Credentials;
  notes?: string[];
  /** Note block names, in the same order as notes. */
  noteNames?: string[];
  /** A hand-written block set the box of this synced resource. */
  placedByHand?: boolean;
  change?: Change;
  health?: Health;
}

export interface Box {
  id: string;
  kind: BoxKind;
  title: string;
  parent?: string;
  provider?: string;
  info?: Info;
  change?: Change;
}

export interface Node extends Info { box: string; hidden?: boolean }

export interface Edge {
  hosts?: string[];
  id: string;
  from: string;
  to: string;
  kind: string;
  via?: string;
  note?: string;
  evidence?: string;
  observed: boolean;
  change?: Change;
}

export interface Scene {
  name: string;
  title: string;
  boxes: Box[];
  nodes: Node[];
  edges: Edge[];
  /** 'space' for a work space (docs/SPACES.md). */
  kind?: string;
  description?: string;
  /** The space's marks compare it with the current map. */
  compared?: boolean;
  /** The space's own validation errors. */
  errors?: string[];
}

export interface System { name: string; title: string; color: string }

/** What one source could not read at the last sync. */
export interface Gap { source: string; type: string; account?: string; skipped: string[] }

export interface Document {
  mcp?: { command: string; directory: string };
  title: string;
  current: Scene;
  targets: Scene[];
  /** Work spaces (docs/SPACES.md). */
  spaces?: Scene[];
  /** Box kind → resource kinds that can be put in it; '' needs no box. */
  placement?: Record<string, string[]>;
  systems: System[] | null;
  errors: string[];
  warnings: number;
  gaps?: Gap[];
  /** The server was started with --edit. */
  editable?: boolean;
  /** The server was started with --live: World can poll /api/live. */
  live?: boolean;
  /** Version of the map files the scene was built from. */
  version?: string;
}
