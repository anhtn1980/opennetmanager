// How feature cards plug into the shell without editing it: each
// `features/<name>/feature.tsx` default-exports a FeatureModule.
import type { ComponentType } from 'react';

/** Who may see a page: signed-in users, the sign-in screens, or first-run setup. */
export type Area = 'app' | 'login' | 'setup';

export interface FeaturePage {
  area: Area;
  /** Absolute path. A path the shell already has replaces its placeholder. */
  path: string;
  Component: ComponentType;
}

export interface FeatureModule {
  pages?: FeaturePage[];
  /** Shown in the top bar of the signed-in layout (for example, sign out). */
  TopBar?: ComponentType;
  /** Always mounted, inside the router (for example, the step-up dialog). */
  Overlay?: ComponentType;
}

export interface FeatureSet {
  pages: FeaturePage[];
  topBar: { name: string; Component: ComponentType }[];
  overlays: { name: string; Component: ComponentType }[];
}

/** Puts the feature pages over the shell's placeholders. Two features may not claim one path. */
export function combineFeatures(
  placeholders: readonly FeaturePage[],
  modules: Record<string, FeatureModule>,
): FeatureSet {
  const pages = new Map(placeholders.map((page) => [page.path, page]));
  const claimed = new Set<string>();
  const set: FeatureSet = { pages: [], topBar: [], overlays: [] };
  for (const name of Object.keys(modules).sort()) {
    const { pages: own = [], TopBar, Overlay } = modules[name] ?? {};
    for (const page of own) {
      if (claimed.has(page.path)) throw new Error(`two features claim the path ${page.path}`);
      claimed.add(page.path);
      pages.set(page.path, page);
    }
    if (TopBar !== undefined) set.topBar.push({ name, Component: TopBar });
    if (Overlay !== undefined) set.overlays.push({ name, Component: Overlay });
  }
  set.pages = [...pages.values()];
  return set;
}

export function discoverFeatures(): Record<string, FeatureModule> {
  return import.meta.glob<FeatureModule>('../features/*/feature.tsx', {
    eager: true,
    import: 'default',
  });
}
