/// <reference lib="webworker" />
/**
 * @file sw.ts
 * @description Harbour's service worker. It precaches the app shell so the app opens without the network, answers navigations with `index.html`, and shows web push notifications (a click focuses or opens the notification's address). It never touches the API, DAV, discovery, or the admin, and it caches no data: calendar, contacts, care and mail live in the app's own IndexedDB layer.
 *
 * The denylist is in `swLogic.ts`. The shell parts (precache, activation, serving) are Frameer's (`frameer/src/sw`, imported relatively: the worker build has no `@frameer` alias); Harbour's install reuses earlier buckets.
 * Built by vite-plugin-pwa (injectManifest), which fills `self.__WB_MANIFEST` with the files of the build. Typechecked with tsconfig.sw.json (the WebWorker library) and left out of the app's tsconfig.
 * Used by: the browser, registered by shell/pwa/usePWA.ts.
 */
import { deleteStaleCaches, isSkipWaiting, manifestEntries, networkFirst, precacheShell, revisionOf, serveShell, serveStatic, type ManifestEntry } from '../../frameer/src/sw';
import { DEV_CACHE, NOTIFICATION_ICON, SHELL_CACHE_PREFIX } from './cacheNames';
import { clickTarget, notificationOptions, parsePush, routeFor } from './swLogic';

declare const self: ServiceWorkerGlobalScope & { __WB_MANIFEST?: Array<string | ManifestEntry> };

const entries = manifestEntries(self.__WB_MANIFEST);
const SHELL_CACHE = `${SHELL_CACHE_PREFIX}${revisionOf(entries)}`;

/**
 * Installing fetches only what the shell does not already hold (`reuse`): files an earlier bucket holds at the same revision are copied from it, and only the rest is fetched.
 */
self.addEventListener('install', (event) => {
  event.waitUntil(precacheShell(entries, { cache: SHELL_CACHE, prefix: SHELL_CACHE_PREFIX, reuse: true }));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      await deleteStaleCaches([{ prefix: SHELL_CACHE_PREFIX, current: SHELL_CACHE }]);
      await self.clients.claim();
    })(),
  );
});

// The page asks for the waiting worker to take over (usePWA.applyUpdate).
self.addEventListener('message', (event) => {
  if (isSkipWaiting(event.data)) void self.skipWaiting();
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  switch (routeFor(url.pathname, request.mode, entries.length > 0)) {
    case 'ignore':
      return;
    case 'dev':
      event.respondWith(networkFirst(event, request, DEV_CACHE));
      return;
    case 'shell':
      event.respondWith(serveShell(request, SHELL_CACHE));
      return;
    case 'static':
      event.respondWith(serveStatic(event, request, { shell: SHELL_CACHE }));
      return;
  }
});

self.addEventListener('push', (event) => {
  const payload = parsePush(event.data ? event.data.text() : null);
  event.waitUntil(self.registration.showNotification(payload.title, notificationOptions(payload, NOTIFICATION_ICON)));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const target = clickTarget(event.notification.data, event.action, self.location.origin);
  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      const open = windows[0];
      if (open) {
        // Focus a window that is already open and take it to the address; a browser that will not navigate it gets a new one.
        try {
          await open.focus();
          await open.navigate(target);
          return;
        } catch {
          // Fall through to a new window.
        }
      }
      await self.clients.openWindow(target);
    })(),
  );
});
