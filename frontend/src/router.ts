/**
 * @file router.ts
 * @description Builds the app's router from the generated route tree. A hover or focus on a link preloads its route (`defaultPreload: 'intent'`, which runs the route's loader too); a route that is still opening after 150 ms shows the stage frame with placeholder rows. Tests pass a memory history to start at any path.
 *
 * Used by: main.tsx and the routing tests.
 */
import { createRouter, type RouterHistory } from '@tanstack/react-router';
import { PendingStage } from './shell/PendingStage';
import { routeTree } from './routeTree.gen';

export function createAppRouter(history?: RouterHistory) {
  return createRouter({ routeTree, history, defaultPreload: 'intent', defaultPendingMs: 150, defaultPendingComponent: PendingStage });
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
