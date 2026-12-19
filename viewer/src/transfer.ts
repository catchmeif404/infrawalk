import { showGitHub } from './github';
import { glyph } from './glyph';
import { t } from './i18n';
import { download } from './image';
import { exportMap, importMap, maxFileBytes, mcpSetup } from './snapshot.ts';
import type { Document, Scene } from './types';

const dialog = document.querySelector<HTMLDialogElement>('#transfer')!;
const body = document.getElementById('transferBody')!;
const input = document.querySelector<HTMLInputElement>('#mapFile')!;
document.getElementById('dismiss')!.onclick = () => dialog.close();
dialog.onclose = () => {
  if (!dialog.open) body.replaceChildren();
};

function open(title: string, html: string) {
  document.getElementById('transferTitle')!.textContent = title;
  document.getElementById('dismiss')!.title = t().cancel;
  body.innerHTML = html;
  dialog.showModal();
}

export function showImport(apply: (doc: Document) => void) {
  const tr = t();
  open(
    tr.importMap,
    `<p>${tr.fileHint}</p><p role="alert"></p><button class="primary">${glyph('upload')}${tr.chooseFile}</button>`,
  );
  body.querySelector('button')!.onclick = () => input.click();
  input.onchange = async () => {
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    const button = body.querySelector('button')!;
    button.disabled = true;
    try {
      if (file.size > maxFileBytes) throw new Error('File too large');
      const doc = importMap(await file.text());
      if (!button.isConnected) return;
      apply(doc);
      dialog.close();
    } catch {
      if (button.isConnected) body.querySelector('[role=alert]')!.textContent = tr.invalidMap;
    } finally {
      button.disabled = false;
    }
  };
}

export function showExport(doc: Document, scene: Scene, capture: () => HTMLCanvasElement) {
  const tr = t();
  open(
    tr.exportMap,
    `<div class="preview"></div>
    <button data-format="png"><b>PNG</b><span>${tr.imageHint}</span>${glyph('download')}</button>
    <button data-format="json"><b>JSON</b><span>${tr.jsonHint}</span>${glyph('download')}</button>
    <p role="alert"></p>`,
  );
  const base = 'infrawalk-' + (scene.title || doc.title || 'map').slice(0, 80);
  const png = body.querySelector<HTMLButtonElement>('[data-format=png]')!;
  const error = body.querySelector<HTMLElement>('[role=alert]')!;
  try {
    const image = capture();
    body.querySelector('.preview')!.append(image);
    png.querySelector('b')!.textContent += ' · ' + image.width + '×' + image.height;
    png.onclick = () => {
      png.disabled = true;
      image.toBlob((blob) => {
        if (!png.isConnected) return;
        png.disabled = false;
        if (!blob) {
          error.textContent = tr.exportError;
          return;
        }
        download(blob, base + '.png');
        dialog.close();
      });
    };
  } catch {
    png.disabled = true;
    error.textContent = tr.exportError;
  }
  body.querySelector<HTMLButtonElement>('[data-format=json]')!.onclick = () => {
    try {
      download(exportMap(doc, scene), base + '.json');
      dialog.close();
    } catch {
      error.textContent = tr.exportError;
    }
  };
}

export function showAI(config: Document['mcp'], allowEdits: boolean) {
  const tr = t();
  if (!config) {
    open(tr.aiTitle, `<p>${tr.aiUnavailable}</p>`);
    return;
  }
  const { command, directory } = config;
  open(
    tr.aiTitle,
    `<select aria-label="MCP client">
    <option value="codex">Codex</option><option value="claude">Claude Code</option>
    <option value="json">Cursor / Claude Desktop · JSON</option></select>
    <p>${tr.aiScope}</p><label><input type="checkbox" ${allowEdits ? '' : 'disabled'}>${tr.aiWrite}</label>
    <strong></strong><p class="instructions"></p><pre tabindex="0"></pre>
    <div class="setup-actions"><button class="primary">${glyph('copy')}<span></span></button>
    <button id="saveConfig">${glyph('download')} JSON</button></div>`,
  );
  const client = body.querySelector('select')!;
  const write = body.querySelector('input')!;
  const code = body.querySelector('pre')!;
  const label = body.querySelector('button span')!;
  function update() {
    body.querySelector('strong')!.textContent = write.checked ? tr.aiWrite : tr.aiRead;
    body.querySelector('.instructions')!.textContent = client.value === 'json' ? tr.aiJson : tr.aiHelp;
    code.textContent = mcpSetup(command, directory, client.value, !write.checked);
    document.getElementById('saveConfig')!.hidden = client.value !== 'json';
    label.textContent = tr.copy;
  }
  client.onchange = write.onchange = update;
  update();
  document.getElementById('saveConfig')!.onclick = () => {
    const json = mcpSetup(command, directory, 'json', !write.checked);
    download(new Blob([json], { type: 'application/json' }), 'infrawalk-mcp.json');
  };
  body.querySelector('button')!.onclick = async () => {
    try {
      await navigator.clipboard.writeText(code.textContent!);
      label.textContent = tr.copied;
    } catch {
      window.getSelection()?.selectAllChildren(code);
      label.textContent = tr.copyFailed;
    }
  };
}

export function openGitHub(doc: Document) {
  open('GitHub', '');
  document.getElementById('transferTitle')!.insertAdjacentHTML('afterbegin', glyph('branch', 21));
  showGitHub(body, !!doc.editable && !!doc.mcp, doc.mcp?.directory ?? '');
}
