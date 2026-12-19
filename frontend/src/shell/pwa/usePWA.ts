/**
 * @file usePWA.ts
 * @description Service worker management: registers the worker once, follows its lifecycle (installed, waiting, controlling), looks for a new version when the app comes back to the screen and every hour while it is on it, and offers "update now".
 *
 * workbox-window is a lazy import, so it is not in the entry chunk, and registration waits for the browser to be idle after first paint. The worker is registered in development too (vite-plugin-pwa serves it there, which the e2e specs rely on). Only the tab whose Reload was pressed reloads when the new worker takes control: the worker controls every open tab at once, and another tab may hold an event or a form half filled in, so it shows the update pill instead and reloads when its own Reload is pressed. An installed app can stay open (or resumed) for days, so the worker is asked to look for a new version (`wb.update()`) when the page becomes visible again and every hour while it is visible, at most once in ten minutes.
 * Used by: PWAHost (the update banner).
 */
import { useEffect, useSyncExternalStore } from 'react';

export interface PWAState {
  /** A worker is controlling this page, so the shell loads without the network. */
  isOfflineReady: boolean;
  /** A new version is installed and waiting, or has taken over while this tab still runs the old one. */
  needsUpdate: boolean;
  /** Why registration failed, or null. */
  error: string | null;
}

interface UsePWAReturn extends PWAState {
  /** Activates the waiting version and reloads this tab once it has taken over (at once when it already has). */
  applyUpdate: () => Promise<void>;
}

/** The least time between two looks for a new version. */
const CHECK_GAP_MS = 10 * 60_000;
/** How often a visible page looks for a new version. */
const CHECK_EVERY_MS = 60 * 60_000;

let state: PWAState = { isOfflineReady: false, needsUpdate: false, error: null };
const listeners = new Set<() => void>();
let started = false;
/** True once this tab's Reload was pressed: only then does the new worker's takeover reload it. */
let reloadWanted = false;
let lastCheck = 0;
let lookForUpdate: (() => Promise<unknown>) | null = null;

function update(partial: Partial<PWAState>): void {
  state = { ...state, ...partial };
  for (const listener of listeners) listener();
}

/** The worker's address: vite-plugin-pwa serves a module worker in development and `sw.js` in the build. */
function workerUrl(): { url: string; type: 'module' | 'classic' } {
  return import.meta.env.DEV ? { url: '/dev-sw.js?dev-sw', type: 'module' } : { url: '/sw.js', type: 'classic' };
}

function reload(): void {
  window.location.reload();
}

/**
 * What a new controlling worker means for this tab: the first worker makes it offline ready; a worker that replaces
 * one (this page ran under a worker already) means the page runs old code, and it reloads only if its own Reload asked.
 */
function onControlling(): void {
  if (!state.isOfflineReady) {
    update({ isOfflineReady: true });
    return;
  }
  if (reloadWanted) reload();
  else update({ needsUpdate: true });
}

/** Asks the worker to look for a new version, unless it looked in the last ten minutes or the page is hidden. */
function checkForUpdate(): void {
  const now = Date.now();
  if (!lookForUpdate || document.visibilityState !== 'visible' || now - lastCheck < CHECK_GAP_MS) return;
  lastCheck = now;
  void lookForUpdate().catch(() => undefined);
}

/**
 * Registers the worker and follows it; the second call does nothing.
 * @public Exported for the tests; the hook calls it after first paint.
 */
export async function startPWA(): Promise<void> {
  if (started || typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return;
  started = true;
  const { Workbox } = await import('workbox-window');
  const { url, type } = workerUrl();
  const wb = new Workbox(url, { type });
  if (navigator.serviceWorker.controller) update({ isOfflineReady: true });

  wb.addEventListener('waiting', () => update({ needsUpdate: true }));
  // Every open tab hears the takeover (an update this tab or another one started); see onControlling.
  wb.addEventListener('controlling', onControlling);
  await wb.register().catch((error: unknown) => update({ error: error instanceof Error ? error.message : 'Registration failed' }));
  // Registering looked for a new version just now.
  lastCheck = Date.now();
  lookForUpdate = () => wb.update();
  document.addEventListener('visibilitychange', checkForUpdate);
  window.addEventListener('online', checkForUpdate);
  window.setInterval(checkForUpdate, CHECK_EVERY_MS);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/**
 * Lets the waiting version take over and reloads this tab when it has; when another tab already let it (nothing waits
 * any more, this tab runs the old code), reloads at once.
 * @public Exported for the tests; the hook returns it.
 */
export async function applyUpdate(): Promise<void> {
  const registration = await navigator.serviceWorker.getRegistration();
  const waiting = registration?.waiting;
  if (!waiting) {
    reload();
    return;
  }
  reloadWanted = true;
  waiting.postMessage({ type: 'SKIP_WAITING' });
}

/** Starts the worker (once, whichever component asks first) and reports its state. */
export function usePWA(): UsePWAReturn {
  useEffect(() => {
    // After first paint, so registration never competes with the first screen.
    const start = () => void startPWA();
    if (typeof requestIdleCallback === 'function') {
      const id = requestIdleCallback(start, { timeout: 3000 });
      return () => cancelIdleCallback(id);
    }
    const id = window.setTimeout(start, 1);
    return () => window.clearTimeout(id);
  }, []);
  const current = useSyncExternalStore(subscribe, () => state);
  return { ...current, applyUpdate };
}
