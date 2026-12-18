// Edit mode (docs/EDIT.md): talks to POST /api/edit of `infrawalk serve
// --edit`. The server prints an address with #token=…; the token is moved out
// of the address into sessionStorage (the address keeps the view), sent with
// every request, and never shown on the page.

const TOKEN_PARAM = 'token';
const TOKEN_STORAGE = 'infrawalk.token';
const HEADER_TOKEN = 'X-Infrawalk-Token';
const API_EDIT = './api/edit';

/** The edits the server knows (internal/edit.OpKind, plus undo). */
export type OpKind = 'title' | 'system' | 'place' | 'unplace' | 'note' | 'remove_note' | 'connect' | 'remove_connection' | 'move'
  | 'new_target' | 'plan_remove' | 'plan_add' | 'plan_undo' | 'add' | 'remove_resource'
  | 'new_space' | 'space_title' | 'delete_space' | 'undo';

/** One edit; which fields count depends on op (see internal/edit.Op). */
export interface EditOp {
  op: OpKind;
  key?: string;
  title?: string;
  system?: string;
  in?: string;
  text?: string;
  name?: string;
  to?: string;
  kind?: string;
  note?: string;
  target?: string;
  /** The work space the edit is made in; '' for the current map. */
  space?: string;
  /** How new_space starts: current, empty or target:<name>. */
  from?: string;
}

/** The server's answer to an edit. */
export interface EditReply {
  ok: boolean;
  status: number;
  message: string;
  file: string;
  version: string;
  changed: string[];
  undo: number;
}

let token = '';

/**
 * takeToken reads the token from the address (#token=…), keeps it for this
 * tab and removes it from the address. Call it before the address is read
 * for the view.
 */
export function takeToken(): string {
  const params = new URLSearchParams(location.hash.slice(1));
  const fromHash = params.get(TOKEN_PARAM);
  if (fromHash) {
    sessionStorage.setItem(TOKEN_STORAGE, fromHash);
    params.delete(TOKEN_PARAM);
    const rest = params.toString();
    history.replaceState(null, '', rest ? `#${rest}` : location.pathname + location.search);
  }
  token = fromHash ?? sessionStorage.getItem(TOKEN_STORAGE) ?? '';
  return token;
}

/** Headers for reading the map; the server asks for the token in edit mode. */
export function readHeaders(): Record<string, string> {
  return token ? { [HEADER_TOKEN]: token } : {};
}

/** The events address; EventSource cannot send headers. */
export function eventsURL(base: string): string {
  return token ? `${base}?${TOKEN_PARAM}=${encodeURIComponent(token)}` : base;
}

/** send posts one edit made against the map at version. */
export async function send(op: EditOp, version: string): Promise<EditReply> {
  const res = await fetch(API_EDIT, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', [HEADER_TOKEN]: token },
    body: JSON.stringify({ version, ...op }),
    cache: 'no-store',
  });
  let body: Record<string, unknown> = {};
  try { body = (await res.json()) as Record<string, unknown>; } catch { /* an empty or non-JSON error */ }
  const str = (k: string) => (typeof body[k] === 'string' ? (body[k] as string) : '');
  return {
    ok: res.ok,
    status: res.status,
    message: res.ok ? str('message') : str('error') || res.statusText,
    file: str('file'),
    version: str('version'),
    changed: Array.isArray(body.changed) ? (body.changed as string[]) : [],
    undo: typeof body.undo === 'number' ? body.undo : 0,
  };
}

// HAND_EDGE starts the ID of a connection written in a hand-written file
// (internal/view edgeID); the rest is its block name.
const HAND_EDGE = 'connection.';

/** handEdgeName is the block name of a hand-written connection, or ''. */
export function handEdgeName(e: { id: string; observed: boolean }): string {
  return !e.observed && e.id.startsWith(HAND_EDGE) ? e.id.slice(HAND_EDGE.length) : '';
}

/** True while focus is in a field where keys are text, not shortcuts. */
export function typing(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  return !!el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);
}

/**
 * renamedKey is the key a resource only sync knew gets once it is named:
 * service["arn:…"] becomes service.<name>. The server names it from the
 * edit's message ("created service demo-api in annotations.iw").
 */
export function renamedKey(oldKey: string, message: string): string {
  if (!oldKey.includes('[')) return oldKey;
  const m = /^created (\S+) (\S+) in /.exec(message);
  return m ? `${m[1]}.${m[2]}` : oldKey;
}
