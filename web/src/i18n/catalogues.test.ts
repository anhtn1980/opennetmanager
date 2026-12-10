import { describe, expect, it } from 'vitest';
import { buildResources, resources, type Catalogue } from './catalogues';
import { createI18n } from './i18n';
import { browserLocale } from './locale';

/** `a.b.c` to text. Anything but a nested object of non-empty strings throws. */
function flatten(catalogue: Catalogue, prefix = ''): Map<string, string> {
  const out = new Map<string, string>();
  for (const [name, value] of Object.entries(catalogue)) {
    const key = `${prefix}${name}`;
    if (typeof value === 'string' && value.trim() !== '') {
      out.set(key, value);
    } else if (typeof value === 'object' && value !== null && !Array.isArray(value)) {
      for (const entry of flatten(value as Catalogue, `${key}.`)) out.set(...entry);
    } else {
      throw new Error(`${key}: expected a non-empty string or an object`);
    }
  }
  return out;
}

const placeholders = (text: string) => (text.match(/\{\{[^}]*\}\}/g) ?? []).sort();

/** Differences between the two languages, over every namespace of both. */
function differences(en: Record<string, Catalogue>, vi: Record<string, Catalogue>): string[] {
  const problems: string[] = [];
  for (const namespace of new Set([...Object.keys(en), ...Object.keys(vi)])) {
    const left = flatten(en[namespace] ?? {});
    const right = flatten(vi[namespace] ?? {});
    for (const key of new Set([...left.keys(), ...right.keys()])) {
      const a = left.get(key);
      const b = right.get(key);
      if (a === undefined) problems.push(`${namespace}:${key} is missing in en`);
      else if (b === undefined) problems.push(`${namespace}:${key} is missing in vi`);
      else if (placeholders(a).join() !== placeholders(b).join()) {
        problems.push(`${namespace}:${key} has different placeholders`);
      }
    }
  }
  return problems.sort();
}

describe('catalogues', () => {
  it('have the same keys and placeholders in en and vi', () => {
    expect(differences(resources.en, resources.vi)).toEqual([]);
  });

  it('are compared in both directions, including whole namespaces', () => {
    const en = { translation: { a: 'x', b: { c: 'y {{n}}' } } };
    const vi = { translation: { b: { c: 'z' }, d: 'w' }, extra: { e: 'v' } };
    expect(differences(en, vi)).toEqual([
      'extra:e is missing in en',
      'translation:a is missing in vi',
      'translation:b.c has different placeholders',
      'translation:d is missing in en',
    ]);
  });

  it('store Vietnamese diacritics composed (NFC)', () => {
    for (const catalogue of Object.values(resources.vi)) {
      for (const text of flatten(catalogue).values()) expect(text).toBe(text.normalize('NFC'));
    }
  });

  it('take feature catalogues as their own namespace', () => {
    const built = buildResources({
      '../features/demo/locales/en.json': { title: 'Demo' },
      '../features/demo/locales/vi.json': { title: 'Minh họa' },
    });
    expect(built.vi.demo).toEqual({ title: 'Minh họa' });
    expect(() => buildResources({ '../features/demo/locales/fr.json': {} })).toThrow();
  });
});

describe('createI18n', () => {
  it('translates at once and switches language', async () => {
    const i18n = createI18n('vi');
    expect(i18n.t('auth.loginTitle')).toBe('Đăng nhập');
    await i18n.changeLanguage('en');
    expect(i18n.t('auth.loginTitle')).toBe('Sign in');
  });
});

describe('browserLocale', () => {
  it.each([
    [['vi-VN', 'en-US'], 'vi'],
    [['fr-FR', 'VI'], 'vi'],
    [['en-GB', 'vi'], 'en'],
    [['fr-FR'], 'en'],
    [[], 'en'],
  ])('picks from %j: %s', (languages, expected) => {
    expect(browserLocale(languages)).toBe(expected);
  });
});
