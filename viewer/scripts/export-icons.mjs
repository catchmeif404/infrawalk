// node scripts/export-icons.mjs <output-directory>
import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { GLTFExporter } from 'three/addons/exporters/GLTFExporter.js';
import { makeIcon } from '../src/icons.ts';
import { iconKinds } from '../src/sculpt.ts';
import { LIGHT, DARK } from '../src/theme.ts';

const directory = process.argv[2];
if (!directory) throw new Error('Specify an output directory for the GLB files');

// The binary exporter reads its blobs through the browser FileReader API.
globalThis.FileReader ??= class {
  async readAsArrayBuffer(blob) {
    this.result = await blob.arrayBuffer();
    this.onloadend();
  }
};

const exporter = new GLTFExporter();
for (const theme of [LIGHT, DARK]) {
  for (const compact of [false, true]) {
    const folder = join(directory, theme.name, compact ? 'compact' : 'detail');
    await mkdir(folder, { recursive: true });
    for (const kind of iconKinds) {
      const { group } = makeIcon(kind, theme, false, compact);
      const model = group.children[0];
      model.name = kind;
      model.material.transparent = false;
      const bytes = await exporter.parseAsync(model, { binary: true });
      await writeFile(join(folder, kind + '.glb'), new Uint8Array(bytes));
    }
  }
}
