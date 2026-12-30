// Runtime observations from `infrawalk serve --live` (docs/LIVE.md). They are
// drawn over the map and never become part of it. Mirrors internal/live (Go).

export interface LiveLink {
  from: string;
  to: string;
  kind: string;
  source?: string;
  first: string;
  last: string;
  count: number;
}

export interface LivePeer {
  key: string;
  last: string;
  inbound: number;
  outbound: number;
  quiet: boolean;
}

export interface LiveSnapshot {
  now: string;
  ttlSeconds: number;
  links: LiveLink[];
  peers: LivePeer[];
  unlisted: number;
  invalid: number;
  dropped: number;
  ended: boolean;
}

/** Both directions between two resources, drawn as one line. */
export interface Contact {
  id: string;
  from: string;
  to: string;
  kind: string;
  /** Only from → to was observed. */
  oneWay: boolean;
  /** Seconds since the last observation when the snapshot was taken. */
  age: number;
}

export interface Digest {
  contacts: Contact[];
  oneWay: Contact[];
  quiet: LivePeer[];
  /** Connections with peers that are not on the map. */
  transient: number;
}

/** At most this many lines are drawn. */
export const MAX_DRAWN = 300;

export function digest(snapshot: LiveSnapshot, shown: (key: string) => boolean): Digest {
  const now = Date.parse(snapshot.now);
  const pairs = new Map<string, Contact>();
  for (const link of snapshot.links) {
    if (link.from === link.to || !shown(link.from) || !shown(link.to)) continue;
    const id = JSON.stringify([...[link.from, link.to].sort(), link.kind]);
    const age = Math.max(0, (now - Date.parse(link.last)) / 1000);
    const pair = pairs.get(id);
    if (!pair) pairs.set(id, { id, from: link.from, to: link.to, kind: link.kind, oneWay: true, age });
    else {
      pair.oneWay = false;
      pair.age = Math.min(pair.age, age);
    }
  }
  const contacts = [...pairs.values()].sort((a, b) => a.age - b.age || a.id.localeCompare(b.id));
  const peers = snapshot.peers.filter((p) => shown(p.key));
  return {
    contacts,
    oneWay: contacts.filter((c) => c.oneWay),
    quiet: peers.filter((p) => p.quiet),
    transient: peers.reduce((sum, p) => sum + p.inbound + p.outbound, 0),
  };
}

/** Strength of a line: 1 when just observed, 0 once the TTL has passed. */
export function strength(age: number, ttl: number) {
  return Math.min(1, Math.max(0, 1 - age / ttl));
}
