// Proves that the project ESLint configuration rejects every construct that
// SEC-020 and the i18n rule forbid. Each fixture is linted as if it lived in
// src/, so the same file patterns apply as for real components.
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { ESLint } from 'eslint';
import { describe, expect, it } from 'vitest';

const root = fileURLToPath(new URL('..', import.meta.url));
const fixtures = new URL('./lint-fixtures/', import.meta.url);
const eslint = new ESLint({ cwd: root });

async function lintFixture(name) {
  const code = readFileSync(new URL(name, fixtures), 'utf8');
  const [result] = await eslint.lintText(code, { filePath: `${root}src/lint-fixture/${name}` });
  return result.messages;
}

const cases = [
  ['dangerously-set-inner-html.tsx', 'no-restricted-syntax', /dangerouslySetInnerHTML/],
  ['dangerously-set-inner-html-spread.tsx', 'no-restricted-syntax', /dangerouslySetInnerHTML/],
  ['inner-html.ts', 'no-restricted-syntax', /innerHTML/],
  ['outer-html.ts', 'no-restricted-syntax', /outerHTML/],
  ['insert-adjacent-html.ts', 'no-restricted-syntax', /insertAdjacentHTML/],
  ['document-write.ts', 'no-restricted-syntax', /document\.write/],
  ['eval.ts', 'no-eval', /eval/],
  ['window-eval.ts', 'no-eval', /eval/],
  ['implied-eval.ts', 'no-implied-eval', /eval/],
  ['new-function.ts', 'no-new-func', /Function/],
  ['literal-text.tsx', 'i18next/no-literal-string', /literal string/],
  ['literal-attribute.tsx', 'i18next/no-literal-string', /literal string/],
  ['literal-template.tsx', 'i18next/no-literal-string', /literal string/],
  ['dangerously-set-inner-html.jsx', 'no-restricted-syntax', /dangerouslySetInnerHTML/],
  ['literal-text.jsx', 'i18next/no-literal-string', /literal string/],
  ['inner-html.mts', 'no-restricted-syntax', /innerHTML/],
  ['eval.mts', 'no-eval', /eval/],
  ['outer-html.cts', 'no-restricted-syntax', /outerHTML/],
  ['new-function.cts', 'no-new-func', /Function/],
  ['inner-html.cjs', 'no-restricted-syntax', /innerHTML/],
  ['object-assign-inner-html.ts', 'no-restricted-syntax', /innerHTML/],
  ['set-html-unsafe.ts', 'no-restricted-syntax', /setHTMLUnsafe/],
  ['window-document-write.ts', 'no-restricted-syntax', /document\.write/],
  ['window-new-function.ts', 'no-restricted-syntax', /Function constructor/],
  ['src-doc.tsx', 'no-restricted-syntax', /srcDoc/],
];

describe('lint rules', () => {
  it.each(cases)('%s is rejected by %s', async (name, ruleId, message) => {
    const messages = await lintFixture(name);
    const hit = messages.find((m) => m.ruleId === ruleId && message.test(m.message));
    expect(hit, JSON.stringify(messages)).toBeDefined();
    expect(hit.severity).toBe(2);
  });

  it('accepts a component that renders text as text', async () => {
    expect(await lintFixture('clean.tsx')).toEqual([]);
  });

  it.each(['js', 'jsx', 'mjs', 'cjs', 'ts', 'tsx', 'mts', 'cts'])(
    'enables the SEC-020 rules for .%s files',
    async (extension) => {
      const config = await eslint.calculateConfigForFile(`${root}src/x.${extension}`);
      for (const rule of ['no-eval', 'no-implied-eval', 'no-new-func', 'no-restricted-syntax']) {
        expect(config.rules[rule]?.[0], rule).toBe(2);
      }
    },
  );

  it('has a case for every fixture', () => {
    const covered = [...cases.map(([name]) => name), 'clean.tsx'].sort();
    expect(readdirSync(fixtures).sort()).toEqual(covered);
  });
});
