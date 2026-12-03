import js from '@eslint/js';
import i18next from 'eslint-plugin-i18next';
import tseslint from 'typescript-eslint';

// SEC-020: device, plugin and network strings are untrusted and are rendered as
// text only. Every rule here is proven by a fixture in scripts/lint-fixtures/.
const htmlSink = '/^(innerHTML|outerHTML)$/';

const untrustedTextRules = [
  {
    selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']",
    message: 'dangerouslySetInnerHTML is forbidden (SEC-020).',
  },
  {
    selector:
      "Property[key.name='dangerouslySetInnerHTML'], Property[key.value='dangerouslySetInnerHTML']",
    message: 'dangerouslySetInnerHTML is forbidden (SEC-020).',
  },
  {
    selector: `AssignmentExpression > MemberExpression.left[property.name=${htmlSink}]`,
    message: 'Assigning innerHTML/outerHTML is forbidden (SEC-020).',
  },
  {
    selector: `AssignmentExpression > MemberExpression.left[property.value=${htmlSink}]`,
    message: 'Assigning innerHTML/outerHTML is forbidden (SEC-020).',
  },
  {
    selector: "CallExpression > MemberExpression.callee[property.name='insertAdjacentHTML']",
    message: 'insertAdjacentHTML is forbidden (SEC-020).',
  },
  {
    selector:
      "CallExpression > MemberExpression.callee[object.name='document'][property.name=/^write(ln)?$/]",
    message: 'document.write is forbidden (SEC-020).',
  },
];

// Attributes whose values are never shown to the user.
const technicalAttributes = [
  'className',
  'styleName',
  'style',
  'type',
  'key',
  'id',
  'htmlFor',
  'name',
  'role',
  'rel',
  'target',
  'href',
  'to',
  'path',
  'method',
  'autoComplete',
  'inputMode',
  'width',
  'height',
  'data-.*',
];

export default tseslint.config(
  { ignores: ['dist/**', 'node_modules/**', 'src/api/gen/**', 'scripts/lint-fixtures/**'] },
  js.configs.recommended,
  tseslint.configs.recommended,
  {
    files: ['**/*.{js,mjs,ts,tsx}'],
    languageOptions: {
      // no-eval and no-new-func only see `window.eval` and friends when these
      // are declared globals.
      globals: { window: 'readonly', globalThis: 'readonly', self: 'readonly', document: 'readonly' },
    },
    rules: {
      'no-eval': 'error',
      'no-implied-eval': 'error',
      'no-new-func': 'error',
      'no-restricted-syntax': ['error', ...untrustedTextRules],
    },
  },
  {
    files: ['scripts/**/*.mjs'],
    languageOptions: { globals: { process: 'readonly', console: 'readonly', URL: 'readonly' } },
  },
  {
    // UI text comes from the i18n catalogues, never from literals in components.
    files: ['src/**/*.{tsx,jsx}'],
    ignores: ['src/**/*.test.{tsx,jsx}'],
    plugins: { i18next },
    rules: {
      'i18next/no-literal-string': [
        'error',
        { mode: 'jsx-only', 'jsx-attributes': { exclude: technicalAttributes } },
      ],
    },
  },
);
