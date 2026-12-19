/**
 * @file cacheNames.ts
 * @description The Cache Storage names and the push constants the service worker shares with its helpers.
 *
 * Harbour keeps only the app shell in Cache Storage; calendar, contacts, care and mail data live in IndexedDB (src/sync), never in the worker.
 * Used by: the service worker.
 */

/** The precached app shell is `harbour-shell-<revision>`; older ones are deleted when a new worker activates. */
export const SHELL_CACHE_PREFIX = 'harbour-shell-';

/** Development only: modules arrive on demand, so what was loaded is kept for when the network is gone. */
export const DEV_CACHE = 'harbour-dev-modules';

/** The icon a notification shows. */
export const NOTIFICATION_ICON = '/icons/icon-192.png';
