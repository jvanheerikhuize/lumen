// Every native control in src/components is accounted for in TECH_STACK.md, "Native controls".
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { test } from 'node:test';

test('TECH_STACK.md counts the native controls of every component', () => {
  const root = new URL('../src/components/', import.meta.url);
  const actual: Record<string, number> = {};
  for (const file of readdirSync(root, { recursive: true, encoding: 'utf8' })) {
    if (!file.endsWith('.tsx')) continue;
    const count = readFileSync(new URL(file, root), 'utf8').match(/<(button|input|select)(?![\w-])/g)?.length;
    if (count) actual[file] = count;
  }

  const doc = readFileSync(new URL('../TECH_STACK.md', import.meta.url), 'utf8');
  const section = doc.split('\n## Native controls\n')[1]?.split('\n## ')[0] ?? '';
  const documented: Record<string, number> = {};
  for (const [, file, count] of section.matchAll(/^\|[^|]+\| `([^`]+\.tsx)` \| (\d+) \|/gm)) {
    documented[file] = (documented[file] ?? 0) + Number(count);
  }

  assert.deepEqual(actual, documented);
});
