/**
 * @file index.ts
 * @description The sync engine: starts the queue (debounced), the realtime manager and the connectivity triggers, keeps the clock, and tells the sync store what is going on (a sync runs, how many writes wait, a quiet note when a write was dropped). The engine starts when the signed-in app mounts and stops at sign-out. The calendar store tells it which collections are in the open windows.
 *
 * Used by: the app shell (through useSyncEngine) and the calendar store.
 */
import { useSyncStore } from '@/stores/syncStore';
import { registerContactSenders } from '../dav/contactsOperations';
import { refetchOpenWindows } from '../dav/windows';
import { pendingCount } from '../offlineDb';
import { syncEvents } from './events';
import { restoreHLCState } from './hlcState';
import { processQueue, type QueueRunner } from './queueProcessor';
import { scheduleSync, setScheduler } from './scheduler';
import { RealtimeManager } from './sseManager';

const manager = new RealtimeManager(syncEvents, () => refetchOpenWindows());
const running = { current: false };
let timer: ReturnType<typeof setTimeout> | null = null;

const runner: QueueRunner = {
  isOnline: () => (typeof navigator === 'undefined' ? true : navigator.onLine),
  running,
  emitter: syncEvents,
  scheduleSync: (delay) => scheduleSync(delay),
  refresh: () => refetchOpenWindows(),
};

function schedule(delayMs: number): void {
  if (timer) clearTimeout(timer);
  timer = setTimeout(() => {
    timer = null;
    void processQueue(runner);
  }, delayMs);
}

/** The sync store follows the engine's events. */
function followEvents(): () => void {
  const store = useSyncStore.getState();
  return syncEvents.subscribe((event) => {
    switch (event.type) {
      case 'sync-start':
        store.setSyncing(true);
        break;
      case 'sync-complete':
        store.setSyncing(false);
        store.setPending(event.pendingCount);
        break;
      case 'sync-error':
        store.setLastNote(event.permanent ? event.message : null);
        break;
      case 'conflicts':
        store.setLastNote(null);
        break;
      default:
        break;
    }
  });
}

/** How many callers hold the engine, and the boot in progress or done. */
let holders = 0;
let booting: Promise<() => void> | null = null;

async function boot(): Promise<() => void> {
  await restoreHLCState();
  registerContactSenders();
  setScheduler(schedule);
  const unfollow = followEvents();
  const onOnline = () => schedule(0);
  window.addEventListener('online', onOnline);
  manager.start();
  useSyncStore.getState().setPending(await pendingCount());
  schedule(0);
  return () => {
    window.removeEventListener('online', onOnline);
    unfollow();
    manager.stop();
    setScheduler(null);
    if (timer) clearTimeout(timer);
    timer = null;
  };
}

/**
 * Starts the engine; returns the function that releases it. The engine is shared: a second call (React's development
 * double mount starts it twice, the first mount cancelled) joins the first, and the engine stops only when every
 * holder has released it. Without this the cancelled mount's stop ran after the second start and left the queue
 * unscheduled, so writes waited until the next page load.
 */
export async function startEngine(): Promise<() => void> {
  holders += 1;
  booting ??= boot();
  const stopBoot = await booting;
  let released = false;
  return () => {
    if (released) return;
    released = true;
    holders -= 1;
    if (holders > 0) return;
    booting = null;
    stopBoot();
  };
}

/** The collections whose realtime topics the open windows need. */
export function watchCollections(ids: readonly string[]): void {
  manager.watchCollections(ids);
}
