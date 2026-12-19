/**
 * @file deviceOwner.ts
 * @description Ties everything this device keeps (every table of `harbour-offline`: calendar windows and objects, cards, books, dinners, answers, the write queue, the sealed mail and its key) to one person. The owner's id lives in `meta`. `claimDevice` runs before the app opens for a person: if the stored owner is someone else, or there is none (data from before owners existed), everything is emptied first, so nobody ever sees or sends another person's data; this browser's push subscription ends then too (it was the previous person's: their notices must not reach the new one). `releaseDevice` empties it on sign-out; with `keepUnsent` (a session that ended without the person choosing) the owner and the writes not sent yet stay for that same person, and a different person's sign-in drops them. Steps run one after another, so a sign-out and the next sign-in never overlap.
 * Used by: the auth store.
 */
import { dropBrowserPush } from './browserPush';
import { emptyDeviceMail } from './mail/deviceMail';
import { offlineDb, pendingCount, setQueueOwner } from './offlineDb';

const OWNER_KEY = 'owner';
const KEPT_META = new Set([OWNER_KEY, 'hlc']);

let chain: Promise<unknown> = Promise.resolve();

/** Runs a step after the ones before it, whether they worked or not. */
function serial<T>(step: () => Promise<T>): Promise<T> {
  const run = chain.then(step, step);
  chain = run.catch(() => undefined);
  return run;
}

/** What the app keeps in localStorage about a person (sidebar pins and folder names, the household's zone); a sign-out takes it away so a shared browser keeps nothing readable. */
function forgetLocal(): void {
  try {
    const store = window.localStorage;
    const keys = Array.from({ length: store.length }, (_, i) => store.key(i) ?? '');
    for (const key of keys) {
      if (key.startsWith('harbour-mail-pane:') || key === 'harbour-household-zone') store.removeItem(key);
    }
  } catch {
    // No storage to empty.
  }
}

async function emptyAll(keepUnsent: boolean): Promise<void> {
  if (!keepUnsent) forgetLocal();
  await emptyDeviceMail();
  const tables = offlineDb.tables.filter((t) => t.name !== 'meta' && !(keepUnsent && t.name === 'queue'));
  await Promise.all(tables.map((t) => t.clear()));
  // The sealing key goes with the mail (emptyDeviceMail); the other meta values (the day warmed, ...) describe data that is gone.
  await offlineDb.meta.filter((m) => !(keepUnsent && KEPT_META.has(m.key))).delete();
}

/** Makes the device this person's: empties it first when it held someone else's data or data of no known owner. Resolves once it is safe to read. */
export function claimDevice(personId: string): Promise<void> {
  setQueueOwner(personId);
  return serial(async () => {
    try {
      const owner = (await offlineDb.meta.get(OWNER_KEY))?.value;
      if (owner !== personId) {
        // Not awaited: the push service may be slow or unreachable, and the app opens without it. The new person's session cannot delete the old row at the server; the push service's 410 does (docs/api/push.md).
        void dropBrowserPush(false);
        await emptyAll(false);
        await offlineDb.meta.put({ key: OWNER_KEY, value: personId });
      }
    } catch {
      // A device that cannot be read keeps nothing the app could show.
    }
  });
}

/** Empties the device (sign-out). `keepUnsent` leaves the writes not sent yet, and their owner, for the same person's next sign-in. */
export function releaseDevice(keepUnsent = false): Promise<void> {
  setQueueOwner(null);
  return serial(async () => {
    try {
      await emptyAll(keepUnsent);
    } catch {
      // Nothing more to forget.
    }
  });
}

/** How many changes this person made that have not reached the server. */
export async function unsentChanges(): Promise<number> {
  try {
    return await pendingCount();
  } catch {
    return 0;
  }
}
