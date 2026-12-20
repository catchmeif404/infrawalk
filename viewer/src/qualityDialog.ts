// The "Map quality" dialog: draws analyze() of the current map. Built with
// textContent only; nothing from the map is ever parsed as HTML.
import { glyph } from './glyph';
import { currentLang, t } from './i18n';
import { EVIDENCE_LEVELS, LEVEL_LABEL } from './evidence';
import { analyze, percent, type LinkRef, type Ratio, type ResourceRef } from './quality';
import type { Document } from './types';

export interface QualityHost {
  /** The loaded document; only called while available() is true. */
  doc: () => Document;
  /** True once a document is loaded, the current map is shown and it is not an imported snapshot. */
  available: () => boolean;
  /** Select a resource through the viewer's own selection. */
  go: (key: string) => void;
  /** Close the page's own open menus (search results, changed files) before the dialog opens. */
  beforeOpen: () => void;
}

const ARROW = ' → ';
const CLOSED_BY_GO = 'go';

function h<K extends keyof HTMLElementTagNameMap>(tag: K, cls = '', text = ''): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text) el.textContent = text;
  return el;
}

export function initQuality(host: QualityHost): { refresh: () => void } {
  const button = document.getElementById('quality') as HTMLButtonElement;
  const dialog = document.getElementById('qualityDialog') as HTMLDialogElement;
  const title = document.getElementById('qualityTitle') as HTMLElement;
  const body = document.getElementById('qualityBody') as HTMLElement;
  const close = document.getElementById('qualityClose') as HTMLButtonElement;
  const openLists = new Set<string>();
  let drawn = '';

  function ratioBar(label: string, r: Ratio, note: string): HTMLElement {
    const box = h('div', 'q-bar');
    const head = h('div', 'q-row');
    head.append(h('span', 'q-label', label), h('b', 'q-pct', percent(r)));
    const track = h('div', 'q-track');
    track.setAttribute('aria-label', label);
    if (r.total > 0) {
      track.setAttribute('role', 'progressbar');
      track.setAttribute('aria-valuemin', '0');
      track.setAttribute('aria-valuemax', String(r.total));
      track.setAttribute('aria-valuenow', String(r.part));
      track.setAttribute('aria-valuetext', `${percent(r)} (${r.part} / ${r.total})`);
    } else {
      track.setAttribute('role', 'img');
      track.setAttribute('aria-label', `${label}: ${percent(r)}`);
    }
    const fill = h('div', 'q-fill');
    fill.style.width = r.total > 0 ? `${(r.part / r.total) * 100}%` : '0%';
    track.append(fill);
    const sub = h('div', 'q-sub');
    sub.append(h('span', 'q-count', `${r.part} / ${r.total}`), h('span', '', note));
    box.append(head, track, sub);
    return box;
  }

  function goButton(ref: ResourceRef): HTMLButtonElement {
    const b = h('button', 'link', ref.title || ref.key);
    b.type = 'button';
    b.dataset.go = ref.key;
    return b;
  }

  function section(id: string, label: string, count: number, note: string, content: HTMLElement[]): HTMLElement {
    const d = h('details', 'q-list');
    d.dataset.id = id;
    d.open = openLists.has(id);
    const s = h('summary');
    const chip = h('b', 'q-n', String(count));
    chip.setAttribute('aria-label', String(count));
    const chev = h('span', 'q-chev');
    chev.setAttribute('aria-hidden', 'true');
    s.append(chev, h('span', 'q-title', label), chip);
    d.append(s);
    if (note && count) d.append(h('p', 'q-note', note));
    if (count) {
      const ul = h('ul');
      ul.append(...content);
      d.append(ul);
    } else d.append(h('p', 'q-note', t().quality.none));
    return d;
  }

  const resourceRow = (r: ResourceRef) => { const li = h('li'); li.append(goButton(r)); return li; };
  const linkRow = (l: LinkRef) => {
    const li = h('li');
    li.append(goButton(l.from), h('span', 'q-arrow', ARROW), goButton(l.to));
    return li;
  };

  function render() {
    const tr = t().quality;
    title.textContent = tr.title;
    close.setAttribute('aria-label', tr.close);
    close.title = tr.close;
    if (!host.available()) return;
    const doc = host.doc();
    const r = analyze(doc.current, doc.gaps ?? []);
    const signature = JSON.stringify([tr.title, r]);
    if (signature === drawn) return;
    drawn = signature;
    const via = t().viaName;
    const parts: HTMLElement[] = [];
    if (r.gaps.length) {
      const warn = h('p', 'q-partial', tr.partial);
      warn.setAttribute('role', 'note');
      parts.push(warn);
    }
    const intro = h('div', 'q-intro');
    intro.append(h('p', '', tr.footer), h('p', 'q-scope', tr.scope));
    parts.push(intro);
    const bars = h('div', 'q-bars');
    bars.append(
      ratioBar(tr.resources, r.resources, tr.resourcesNote),
      ratioBar(tr.connections, r.connections, tr.connectionsNote),
    );
    parts.push(bars);
    if (r.permissions) parts.push(h('p', 'q-note', tr.permissions(r.permissions)));
    const review = h('section', 'q-review');
    review.append(h('h3', '', tr.review));
    review.append(
      section('unconnected', tr.unconnected, r.unconnected.length, tr.unconnectedNote, r.unconnected.map(resourceRow)),
      section('placement', tr.placement, r.placement.length, tr.placementNote, r.placement.map(resourceRow)),
      section('manual', tr.manual, r.manual.length, tr.manualNote, r.manual.map(linkRow)),
    );
    if (r.gaps.length) {
      review.append(section('gaps', tr.gaps, r.gaps.length, '', r.gaps.map(g => {
        const li = h('li');
        const name = `${g.type} “${g.source}”`;
        if (g.account) li.append(goButton({ key: g.account, title: name, kind: '' }));
        else li.append(h('span', '', name));
        li.append(h('span', 'q-gap', `: ${g.skipped.join(' · ')}`));
        return li;
      })));
    }
    parts.push(review);
    if (EVIDENCE_LEVELS.some(l => r.levels[l])) {
      const lang = currentLang();
      const box = h('section', 'q-levels');
      box.append(h('h3', '', tr.levels), h('p', 'q-note', tr.levelsNote));
      const ul = h('ul', 'q-lv');
      for (const l of EVIDENCE_LEVELS) {
        if (!r.levels[l]) continue;
        const li = h('li', `q-ev ev-${l}`);
        li.append(h('span', 'evl', LEVEL_LABEL[l][lang]), h('b', 'q-count', String(r.levels[l])));
        ul.append(li);
      }
      box.append(ul);
      parts.push(box);
    }
    if (r.evidence.length) {
      parts.push(section('evidence', tr.evidence, r.evidence.length, '', r.evidence.map(e => {
        const li = h('li', 'q-ev');
        li.append(h('span', '', e.via ? via[e.via] ?? e.via.replace(/_/g, ' ') : tr.unspecified), h('b', 'q-count', String(e.count)));
        return li;
      })));
    }
    const foot = h('footer', 'q-foot');
    foot.append(h('p', '', tr.cliTip), h('code', '', tr.cli));
    parts.push(foot);
    const focused = document.activeElement instanceof HTMLElement && body.contains(document.activeElement) ? document.activeElement : undefined;
    const focusGo = focused?.dataset.go;
    const focusId = focused?.closest('summary')?.parentElement?.dataset.id;
    const top = body.scrollTop;
    body.replaceChildren(...parts);
    body.scrollTop = top;
    if (focusGo) body.querySelector<HTMLElement>(`[data-go="${CSS.escape(focusGo)}"]`)?.focus();
    else if (focusId) body.querySelector<HTMLElement>(`[data-id="${CSS.escape(focusId)}"] > summary`)?.focus();
  }

  function renderButton() {
    const tr = t().quality;
    button.hidden = !host.available();
    button.title = tr.button;
    button.setAttribute('aria-label', tr.button);
    button.replaceChildren();
    button.insertAdjacentHTML('afterbegin', glyph('check'));
  }

  function refresh() {
    renderButton();
    if (!dialog.open) return;
    if (button.hidden) { dialog.close(); return; }
    render();
  }

  button.addEventListener('click', () => {
    if (dialog.open) return;
    host.beforeOpen();
    drawn = '';
    render();
    dialog.showModal();
    close.focus();
  });
  // Escape only closes this dialog; nothing else in the page may react to it.
  dialog.addEventListener('keydown', ev => { if (ev.key === 'Escape') ev.stopPropagation(); });
  close.addEventListener('click', () => dialog.close());
  // A click on the backdrop (the dialog element itself) also closes it.
  dialog.addEventListener('click', ev => { if (ev.target === dialog) dialog.close(); });
  dialog.addEventListener('close', () => {
    if (dialog.returnValue !== CLOSED_BY_GO && !button.hidden) button.focus();
    dialog.returnValue = '';
    drawn = '';
  });
  body.addEventListener('toggle', ev => {
    const d = ev.target as HTMLDetailsElement;
    const id = d.dataset?.id;
    if (!id) return;
    if (d.open) openLists.add(id); else openLists.delete(id);
  }, true);
  body.addEventListener('click', ev => {
    const key = (ev.target as Element).closest<HTMLElement>('[data-go]')?.dataset.go;
    if (!key) return;
    dialog.close(CLOSED_BY_GO);
    host.go(key);
  });

  return { refresh };
}
