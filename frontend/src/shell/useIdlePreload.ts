/**
 * @file useIdlePreload.ts
 * @description After the first screen is up, loads the code of the places a person goes next (the command palette and what it searches, the compose body, Mail, Settings) one chunk per idle moment, so the first visit costs what a revisit does. Only code is fetched: the routes' data loaders still run on intent. It does nothing when the browser asks to save data.
 * Used by: AppShell.
 */
import { useEffect } from 'react';
import { useRouter, type AnyRouter } from '@tanstack/react-router';
import { composeBodyChunk, composeWindowChunk, warmComposeEditor } from '@/features/mail/composeChunks';
import { whenIdle } from '@/lib/whenIdle';
import { paletteChunk } from './paletteChunk';

type Task = (router: AnyRouter) => Promise<unknown> | undefined;

/** The route ids whose split chunks are loaded for a section. */
function routeChunks(prefix: string): Task {
  return (router) => Promise.all(Object.keys(router.routesById).filter((id) => id === prefix || id.startsWith(`${prefix}/`)).map((id) => router.loadRouteChunk(router.routesById[id])));
}

/** In the order a person is likely to need them. */
const TASKS: readonly Task[] = [
  // The palette's code, then what it searches on the device, so its first open reads nothing.
  () => paletteChunk.preload().then(() => import('./paletteIndex')).then((m) => m.warmPaletteIndex()),
  // The compose store, the accounts and the compose route's page too: the first new mail (a phone's opens the page) then waits for nothing but its own draft.
  () => Promise.all([composeWindowChunk.preload(), composeBodyChunk.preload(), import('@/stores/composeStore'), import('@/stores/mailAccountsStore'), import('@/lib/compose'), import('@/features/mail/ComposeView')]),
  () => warmComposeEditor(),
  routeChunks('/mail'),
  routeChunks('/settings'),
];

let started = false;

function saveData(): boolean {
  return Boolean((navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData);
}

export function useIdlePreload(): void {
  const router = useRouter();
  useEffect(() => {
    if (started || saveData()) return;
    let cancel = () => undefined as void;
    let next = 0;
    const step = () => {
      cancel = whenIdle(() => {
        const task = TASKS[next++];
        if (!task) {
          started = true;
          return;
        }
        // A failed chunk is fetched again when it is needed; the next one still loads.
        void Promise.resolve(task(router)).then(step, step);
      });
    };
    step();
    return () => cancel();
  }, [router]);
}
