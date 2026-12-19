/**
 * @file sseManager.ts
 * @description Realtime: PocketBase's server-sent events for the calendar. A `calendar/<collection>` message (never event data) refetches the open windows in the conditional way, unless it is this device's own echo (its version is already known, see versions.ts); a rule change always refetches. Dinners are PocketBase record events. After a dropped connection comes back (`PB_CONNECT` with a new client id), events were lost, so everything open is refetched. Messages of one collection are handled one after the other and behind this device's own writes to it (recordLocks).
 *
 * Used by: the engine.
 */
import { subscribeCalendar, subscribeMeals, subscribeReconnect, type CalendarMessage } from '@/api/calendarApi';
import type { SyncEventEmitter } from './events';
import { withRecordLock } from './recordLocks';
import { isKnownMessage } from './versions';

/** The topics, injectable so tests need no server. */
export interface RealtimeSource {
  calendar: (collectionId: string, onMessage: (message: CalendarMessage) => void) => () => void;
  meals: (onChange: () => void) => () => void;
  reconnect: (onReconnect: () => void) => () => void;
}

const LIVE_SOURCE: RealtimeSource = { calendar: subscribeCalendar, meals: subscribeMeals, reconnect: subscribeReconnect };

export class RealtimeManager {
  private collections = new Map<string, () => void>();
  private others: Array<() => void> = [];
  private started = false;

  /** `refresh` refetches the open windows (conditionally). */
  constructor(
    private readonly emitter: SyncEventEmitter,
    private readonly refresh: () => Promise<void>,
    private readonly source: RealtimeSource = LIVE_SOURCE,
  ) {}

  /** Handles a message behind this device's writes to the collection; an echo or a duplicate does nothing. */
  handleMessage(message: CalendarMessage): Promise<void> {
    return withRecordLock(`calendar/${message.collection}`, async () => {
      if (isKnownMessage(message)) return;
      await this.refresh();
    }).catch(() => undefined);
  }

  /** Follows exactly these collections (the ones in the open windows); others are let go. */
  watchCollections(ids: readonly string[]): void {
    const wanted = new Set(ids);
    for (const [id, unsubscribe] of this.collections) {
      if (!wanted.has(id)) {
        unsubscribe();
        this.collections.delete(id);
      }
    }
    if (!this.started) return;
    for (const id of wanted) if (!this.collections.has(id)) this.collections.set(id, this.source.calendar(id, (message) => void this.handleMessage(message)));
  }

  start(initial: readonly string[] = []): void {
    this.stop();
    this.started = true;
    this.others.push(
      this.source.meals(() => {
        this.emitter.emit({ type: 'meals-changed' });
        void this.refresh().catch(() => undefined);
      }),
      // Events sent while the connection was down were lost: every open window starts over.
      this.source.reconnect(() => void this.refresh().catch(() => undefined)),
    );
    this.watchCollections(initial);
  }

  stop(): void {
    for (const unsubscribe of [...this.collections.values(), ...this.others]) {
      try {
        unsubscribe();
      } catch (error) {
        console.warn('[sync] unsubscribing failed', error);
      }
    }
    this.collections.clear();
    this.others = [];
    this.started = false;
  }
}
