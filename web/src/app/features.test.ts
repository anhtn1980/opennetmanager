import { describe, expect, it } from 'vitest';
import { combineFeatures, type FeaturePage } from './features';

const Placeholder = () => null;
const Screen = () => null;
const Slot = () => null;
const placeholders: FeaturePage[] = [{ area: 'login', path: '/login', Component: Placeholder }];

describe('combineFeatures', () => {
  it('lets a feature replace a placeholder and add pages and slots', () => {
    const set = combineFeatures(placeholders, {
      auth: {
        pages: [
          { area: 'login', path: '/login', Component: Screen },
          { area: 'app', path: '/password', Component: Screen },
        ],
        TopBar: Slot,
        Overlay: Slot,
      },
    });
    expect(set.pages.map((page) => [page.path, page.Component])).toEqual([
      ['/login', Screen],
      ['/password', Screen],
    ]);
    expect(set.topBar).toEqual([{ name: 'auth', Component: Slot }]);
    expect(set.overlays).toEqual([{ name: 'auth', Component: Slot }]);
  });

  it('refuses two features claiming one path', () => {
    const claim = { pages: [{ area: 'app' as const, path: '/x', Component: Screen }] };
    expect(() => combineFeatures([], { a: claim, b: claim })).toThrow('/x');
  });
});
