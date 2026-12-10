import { describe, expect, it } from 'vitest';
import { localPath } from './returnPath';

const origin = 'http://onm.test';

/** Where a browser goes with the value as a redirect target. */
const lands = (target: string) => new URL(target, `${origin}/login`).origin;

// String.raw keeps every backslash as written.
describe('localPath', () => {
  it.each([
    ['//other.example/phish', '/other.example/phish'],
    ['/.//other.example/dot', '/other.example/dot'],
    [String.raw`\\other.example/backslash`, '/other.example/backslash'],
    [String.raw`/\other.example/x`, '/other.example/x'],
    [String.raw`\/other.example/x`, '/other.example/x'],
    [String.raw`/.\\other.example/x`, '/other.example/x'],
    ['///other.example/x', '/other.example/x'],
    ['/..//other.example/x', '/other.example/x'],
    ['/%2e//other.example/x', '/other.example/x'],
    ['/%2E%2e//other.example/x', '/other.example/x'],
    ['/\t/other.example/x', '/other.example/x'],
    ['\n//other.example/x', '/other.example/x'],
    [' //other.example/x', '/ /other.example/x'],
    ['https://other.example/x', '/https:/other.example/x'],
    ['javascript:alert(1)', '/javascript:alert(1)'],
    ['//', '/'],
    ['', '/'],
  ])('keeps %j on this origin', (pathname, expected) => {
    const target = localPath(pathname, '');
    expect(target).toBe(expected);
    expect(target).not.toMatch(/^[\\/]{2}/);
    expect(lands(target)).toBe(origin);
  });

  it.each(['/', '/inventory', '/inventory/', '/devices/a%2Fb', '/a.b/..c'])(
    'leaves the ordinary path %j and any query alone',
    (pathname) => {
      const search = String.raw`?q=//other.example&r=\x`;
      expect(localPath(pathname, search)).toBe(pathname + search);
    },
  );
});
