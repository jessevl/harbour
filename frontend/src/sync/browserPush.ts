/**
 * @file browserPush.ts
 * @description This browser's push subscription as the session sees it. A push subscription belongs to the person who turned it on, so it ends with their session: `dropBrowserPush` asks the server to forget this browser's row (when the session can still ask) and unsubscribes at the push service, so no notice of theirs (a care ask, "New mail" with sender and subject) reaches the next person on a shared device. A row the server could not be told about dies at the push service: the next send gets 410 and the server deletes it (docs/api/push.md). `keepBrowserPushAcross` carries this browser's subscription and its choices over a password change, which removes every subscription of the person at the server.
 * Used by: the auth store (sign-out, an ended session, a password change) and the device owner (a new person on the device).
 */
import { addPushSubscription, listPushSubscriptions, patchPushSubscription, removePushSubscription } from '@/api/pushApi';

/** How long a sign-out waits for the server and the push service before it goes on without them. */
const WAIT_MS = 3000;

/** Resolves with the promise's value, or undefined once `ms` have passed or it failed; never rejects. */
function within<T>(promise: Promise<T>, ms: number): Promise<T | undefined> {
  return new Promise((resolve) => {
    const timer = setTimeout(() => resolve(undefined), ms);
    promise.then(
      (value) => {
        clearTimeout(timer);
        resolve(value);
      },
      () => {
        clearTimeout(timer);
        resolve(undefined);
      },
    );
  });
}

/** The browser's subscription, without waiting for a worker that is not registered (a sign-out must not hang on it). */
async function browserSubscription(): Promise<PushSubscription | null> {
  if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return null;
  try {
    const registration = await navigator.serviceWorker.getRegistration();
    return (await registration?.pushManager?.getSubscription()) ?? null;
  } catch {
    return null;
  }
}

async function forgetAtServer(endpoint: string): Promise<void> {
  const row = (await listPushSubscriptions()).find((s) => s.endpoint === endpoint);
  if (row) await removePushSubscription(row.id);
}

/**
 * Ends this browser's push subscription. With `tellServer` the signed-in person's row for it is deleted first (the
 * session must still be valid); either way the browser unsubscribes. Never rejects, and gives up after a few seconds.
 */
export async function dropBrowserPush(tellServer: boolean): Promise<void> {
  const subscription = await within(browserSubscription(), WAIT_MS);
  if (!subscription) return;
  if (tellServer) await within(forgetAtServer(subscription.endpoint), WAIT_MS);
  await within(subscription.unsubscribe(), WAIT_MS);
}

/**
 * Runs `change` (a password change, which removes every push subscription of the person at the server) and
 * subscribes this browser again afterwards with the choices it had, when it had a row. The change's own result or
 * error is returned as is; failing to subscribe again only leaves this device off, as Settings then shows.
 */
export async function keepBrowserPushAcross<T>(change: () => Promise<T>): Promise<T> {
  const subscription = await within(browserSubscription(), WAIT_MS);
  const row = subscription ? await within(listPushSubscriptions().then((rows) => rows.find((r) => r.endpoint === subscription.endpoint)), WAIT_MS) : undefined;
  const result = await change();
  if (subscription && row) {
    const json = subscription.toJSON();
    const p256dh = json.keys?.p256dh ?? '';
    const auth = json.keys?.auth ?? '';
    if (json.endpoint && p256dh && auth) {
      await within(
        addPushSubscription({ endpoint: json.endpoint, keys: { p256dh, auth }, label: row.label }).then((id) => patchPushSubscription(id, { kinds: row.kinds, mailAccounts: row.mailAccounts, preview: row.preview })),
        WAIT_MS,
      );
    }
  }
  return result;
}
