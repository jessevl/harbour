/**
 * @file events.ts
 * @description The sync engine's event bus: what the queue, the windows and the realtime manager announce (a sync started or ended, a window changed, a write conflicted, an object changed elsewhere) and who listens (the sync store and the calendar store). A throwing listener never stops the others.
 *
 * Used by: the engine modules, the sync store and the calendar store.
 */

export type SyncEvent =
  | { type: 'sync-start' }
  | { type: 'sync-complete'; pendingCount: number }
  | { type: 'sync-error'; operation: string; message: string; permanent: boolean }
  /** Cached windows or objects changed in IndexedDB (an optimistic change, a refetch): views reload from there. */
  | { type: 'windows-changed' }
  | { type: 'meals-changed' }
  | { type: 'books-changed'; book: string }
  /** `conflicts` came with a 200: the server kept the change and says which fields someone else changed too. */
  | { type: 'conflicts'; objectId: string; fields: string[] }
  /** A 412: the object changed elsewhere; the panel shows "Changed elsewhere". */
  | { type: 'changed-elsewhere'; objectId: string }
  /** A queued create got its real id. */
  | { type: 'id-replaced'; from: string; to: string };

export type SyncEventListener = (event: SyncEvent) => void;

export class SyncEventEmitter {
  private listeners = new Set<SyncEventListener>();

  /** Subscribes to sync events. Returns the unsubscribe function. */
  subscribe(listener: SyncEventListener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  emit(event: SyncEvent): void {
    for (const listener of this.listeners) {
      try {
        listener(event);
      } catch (error) {
        console.warn('[sync] listener failed', error);
      }
    }
  }

  clear(): void {
    this.listeners.clear();
  }
}

/** The one bus of the app. */
export const syncEvents = new SyncEventEmitter();
