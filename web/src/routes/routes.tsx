import type { ComponentType } from 'react';
import { Outlet, redirect, type LoaderFunctionArgs, type RouteObject } from 'react-router';
import { redirectFor } from '../app/access';
import type { Area } from '../app/features';
import { Gate } from '../app/Gate';
import { AppLayout, PublicLayout } from '../app/layouts';
import type { Services } from '../app/services';
import { CrashNotice } from '../components/CrashNotice';
import { Loading } from '../components/Loading';
import { NotFoundPage } from './pages';
import { localPath } from './returnPath';

/**
 * The route table with the auth guard. The loaders redirect according to the
 * session state; {@link followSession} reruns them when that state changes.
 */
export function buildRoutes({ session, features }: Services): RouteObject[] {
  // The page a visitor was refused or thrown out of, to go back to after signing
  // in. It comes from the requested URL, so it passes through localPath; it is
  // held in memory only.
  let returnTo: string | undefined;

  function guard(area: Area) {
    return ({ request }: LoaderFunctionArgs) => {
      const state = session.getState();
      const target = redirectFor(state, area);
      if (state.status === 'anonymous' && state.reason === 'signed-out') {
        returnTo = undefined;
      } else if (area === 'app' && target === '/login') {
        const { pathname, search } = new URL(request.url);
        returnTo = localPath(pathname, search);
      }
      if (target === undefined) {
        if (area === 'app' && state.status === 'authenticated') returnTo = undefined;
        return null;
      }
      if (target !== '/') return redirect(target);
      // Used once: a return page that is itself a sign-in screen (from a link to
      // `//login`) would otherwise send the visitor to it again and again.
      const back = returnTo ?? target;
      returnTo = undefined;
      return redirect(back);
    };
  }

  const pagesOf = (area: Area): RouteObject[] =>
    features.pages
      .filter((page) => page.area === area)
      .map(({ path, Component }) => ({ path, Component }));

  function section(area: Area, Layout: ComponentType, pages: RouteObject[]): RouteObject {
    return {
      id: area,
      element: <Gate area={area} />,
      loader: guard(area),
      children: [
        {
          Component: Layout,
          // The inner boundary keeps the layout around a page that fails.
          children: [{ ErrorBoundary: CrashNotice, children: pages }],
        },
      ],
    };
  }

  return [
    {
      element: (
        <>
          <Outlet />
          {features.overlays.map(({ name, Component }) => (
            <Component key={name} />
          ))}
        </>
      ),
      ErrorBoundary: CrashNotice,
      HydrateFallback: Loading,
      children: [
        section('app', AppLayout, [...pagesOf('app'), { path: '*', Component: NotFoundPage }]),
        section('login', PublicLayout, pagesOf('login')),
        section('setup', PublicLayout, pagesOf('setup')),
      ],
    },
  ];
}

/** Reruns the guard after every change of the session. */
export function followSession(
  router: { revalidate(): Promise<void> },
  { session }: Services,
): () => void {
  return session.subscribe(() => void router.revalidate());
}
