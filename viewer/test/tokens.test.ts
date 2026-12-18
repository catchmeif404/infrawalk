// Run with: npm test (node --test strips the types).
// docs/BRAND.md 8: colours live in the tokens only, so the brand changes in
// one place. style.css may name colours inside its :root blocks; TypeScript
// only in theme.ts; index.html nowhere.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const SRC = join(import.meta.dirname, '..', 'src');
const COLOR = /#[0-9a-fA-F]{3,8}\b|rgba?\(/;

function offenders(text: string): string[] {
  return text.split('\n').filter(l => COLOR.test(l)).map(l => l.trim());
}

test('style.css names colours only in its token blocks', () => {
  const css = readFileSync(join(SRC, 'style.css'), 'utf8').replace(/:root(\[data-theme="dark"\])?\s*\{[^}]*\}/g, '');
  assert.deepEqual(offenders(css), []);
});

test('TypeScript names colours only in theme.ts', () => {
  for (const f of readdirSync(SRC).filter(f => f.endsWith('.ts') && f !== 'theme.ts')) {
    assert.deepEqual(offenders(readFileSync(join(SRC, f), 'utf8')), [], f);
  }
});

test('index.html names no colours', () => {
  assert.deepEqual(offenders(readFileSync(join(SRC, '..', 'index.html'), 'utf8')), []);
});
