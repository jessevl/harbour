/**
 * @file pushStore.ts
 * @description The push subscriptions of the signed-in person and this device's place among them: turning this device on (permission, then `pushManager.subscribe` with the server's key, then the POST with a label such as "iPhone · Safari"), turning it off, changing what it is told, and removing another device. The worker's registration is the browser's `serviceWorker.ready`; the subscription's endpoint says which row is this device.
 * Used by: Settings, Notifications.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { addPushSubscription, getPushKey, listPushSubscriptions, patchPushSubscription, removePushSubscription, type PushChange, type PushSubscriptionInfo } from '@/api/pushApi';
import { deviceLabel, keyBytes } from '@/lib/pushSupport';

/** How long to wait for the worker before saying notifications are not ready. */
const READY_MS = 10_000;

interface PushState {
  subscriptions: PushSubscriptionInfo[];
  /** The endpoint of this browser's subscription, when it has one. */
  endpoint: string;
  loaded: boolean;
  busy: boolean;
  error: string | null;

  load: () => Promise<void>;
  turnOn: () => Promise<void>;
  turnOff: () => Promise<void>;
  change: (id: string, change: PushChange) => Promise<void>;
  remove: (id: string) => Promise<void>;
}

async function registration(): Promise<ServiceWorkerRegistration> {
  const timeout = new Promise<never>((_, reject) => setTimeout(() => reject(new Error('Notifications are not ready yet. Reload the app and try again.')), READY_MS));
  return Promise.race([navigator.serviceWorker.ready, timeout]);
}

async function thisEndpoint(): Promise<string> {
  if (!('serviceWorker' in navigator)) return '';
  try {
    const reg = await navigator.serviceWorker.getRegistration();
    return (await reg?.pushManager.getSubscription())?.endpoint ?? '';
  } catch {
    return '';
  }
}

/** The row that is this browser's, when it has one. */
export function selectThisDevice(state: Pick<PushState, 'subscriptions' | 'endpoint'>): PushSubscriptionInfo | null {
  return state.endpoint === '' ? null : (state.subscriptions.find((s) => s.endpoint === state.endpoint) ?? null);
}

export const usePushStore = create<PushState>()(
  devtools(
    (set, get) => ({
      subscriptions: [],
      endpoint: '',
      loaded: false,
      busy: false,
      error: null,

      load: async () => {
        try {
          const [subscriptions, endpoint] = await Promise.all([listPushSubscriptions(), thisEndpoint()]);
          set({ subscriptions, endpoint, loaded: true, error: null }, false, 'load');
        } catch (error) {
          set({ loaded: true, error: error instanceof Error ? error.message : 'Could not load the devices' }, false, 'load/error');
        }
      },

      turnOn: async () => {
        set({ busy: true, error: null }, false, 'turnOn');
        try {
          const permission = await Notification.requestPermission();
          if (permission !== 'granted') throw new Error('Notifications are blocked. Allow them for Harbour in this browser’s settings.');
          const reg = await registration();
          const key = await getPushKey();
          const sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) });
          const json = sub.toJSON();
          const p256dh = json.keys?.p256dh ?? '';
          const auth = json.keys?.auth ?? '';
          if (!json.endpoint || !p256dh || !auth) throw new Error('This browser gave no usable subscription.');
          await addPushSubscription({ endpoint: json.endpoint, keys: { p256dh, auth }, label: deviceLabel(navigator.userAgent) });
          set({ subscriptions: await listPushSubscriptions(), endpoint: json.endpoint }, false, 'turnOn/done');
        } catch (error) {
          set({ error: error instanceof Error ? error.message : 'Could not turn notifications on' }, false, 'turnOn/error');
        } finally {
          set({ busy: false }, false, 'turnOn/end');
        }
      },

      turnOff: async () => {
        const mine = selectThisDevice(get());
        set({ busy: true, error: null }, false, 'turnOff');
        try {
          if (mine) await removePushSubscription(mine.id);
          const reg = await navigator.serviceWorker.getRegistration();
          await (await reg?.pushManager.getSubscription())?.unsubscribe();
          set({ subscriptions: await listPushSubscriptions(), endpoint: '' }, false, 'turnOff/done');
        } catch (error) {
          set({ error: error instanceof Error ? error.message : 'Could not turn notifications off' }, false, 'turnOff/error');
        } finally {
          set({ busy: false }, false, 'turnOff/end');
        }
      },

      change: async (id, change) => {
        const updated = await patchPushSubscription(id, change);
        set({ subscriptions: get().subscriptions.map((s) => (s.id === id ? updated : s)) }, false, 'change');
      },

      remove: async (id) => {
        await removePushSubscription(id);
        set({ subscriptions: await listPushSubscriptions() }, false, 'remove');
      },
    }),
    { name: 'push' },
  ),
);
