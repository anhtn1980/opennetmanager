import type { Area } from './features';
import type { SessionState } from './session';

/**
 * Where a visitor of `area` belongs instead, or `undefined` to stay. While the
 * state is unknown (loading, error) nobody is moved.
 */
export function redirectFor(
  state: SessionState,
  area: Area,
): '/' | '/login' | '/setup' | undefined {
  switch (state.status) {
    case 'setup':
      return area === 'setup' ? undefined : '/setup';
    case 'anonymous':
      return area === 'login' ? undefined : '/login';
    case 'authenticated':
      return area === 'app' ? undefined : '/';
    default:
      return undefined;
  }
}
