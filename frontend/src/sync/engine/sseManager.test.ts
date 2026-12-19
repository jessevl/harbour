/**
 * @file sseManager.test.ts
 * @description Echo handling and realtime: a message that is not newer than the version the device has taken in is its own echo and refetches nothing; a newer one, or a rule change, refetches; a message of a collection waits behind the device's own write to it; a reconnect refetches everything open.
 */
import { describe, expect, it, vi } from 'vitest';
import type { CalendarMessage } from '@/api/calendarApi';
import { SyncEventEmitter } from './events';
import { withRecordLock } from './recordLocks';
import { RealtimeManager, type RealtimeSource } from './sseManager';
import { noteCollectionVersion, resetVersions } from './versions';

function setup() {
  resetVersions();
  const handlers = new Map<string, (message: CalendarMessage) => void>();
  const callbacks: { meals: () => void; reconnect: () => void } = { meals: () => undefined, reconnect: () => undefined };
  const source: RealtimeSource = {
    calendar: (id, onMessage) => {
      handlers.set(id, onMessage);
      return () => handlers.delete(id);
    },
    meals: (onChange) => {
      callbacks.meals = onChange;
      return () => undefined;
    },
    reconnect: (onReconnect) => {
      callbacks.reconnect = onReconnect;
      return () => undefined;
    },
  };
  const refresh = vi.fn(async () => undefined);
  const manager = new RealtimeManager(new SyncEventEmitter(), refresh, source);
  return { manager, refresh, handlers, callbacks };
}

describe('realtime echo handling', () => {
  it('ignores a message whose version the device already took in (its own echo)', async () => {
    const { manager, refresh } = setup();
    noteCollectionVersion('c1', 412, 3);
    await manager.handleMessage({ collection: 'c1', modseq: 412, ruleEpoch: 3, changed: ['o1'] });
    await manager.handleMessage({ collection: 'c1', modseq: 411, ruleEpoch: 3, changed: ['o1'] });
    expect(refresh).not.toHaveBeenCalled();
  });

  it('refetches for a newer version and for a rule change', async () => {
    const { manager, refresh } = setup();
    noteCollectionVersion('c1', 412, 3);
    await manager.handleMessage({ collection: 'c1', modseq: 413, ruleEpoch: 3, changed: ['o1'] });
    await manager.handleMessage({ collection: 'c1', ruleEpoch: 4, rules: true });
    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it('refetches for a collection it knows nothing about yet', async () => {
    const { manager, refresh } = setup();
    await manager.handleMessage({ collection: 'c9', modseq: 1, ruleEpoch: 1, changed: [] });
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('waits behind the device\'s own write to the collection, then recognises its echo', async () => {
    const { manager, refresh } = setup();
    const order: string[] = [];
    const write = withRecordLock('calendar/c1', async () => {
      await new Promise((resolve) => setTimeout(resolve, 20));
      noteCollectionVersion('c1', 500, 3); // the write's own refetch took the version in
      order.push('write');
    });
    const message = manager.handleMessage({ collection: 'c1', modseq: 500, ruleEpoch: 3, changed: ['o1'] }).then(() => order.push('message'));
    await Promise.all([write, message]);
    expect(order).toEqual(['write', 'message']);
    expect(refresh).not.toHaveBeenCalled();
  });

  it('follows the collections it is told to and lets the others go', () => {
    const { manager, handlers } = setup();
    manager.start(['c1', 'c2']);
    expect([...handlers.keys()]).toEqual(['c1', 'c2']);
    manager.watchCollections(['c2', 'c3']);
    expect([...handlers.keys()].sort()).toEqual(['c2', 'c3']);
    manager.stop();
    expect(handlers.size).toBe(0);
  });

  it('refetches everything open after a reconnect and after a dinner changed', async () => {
    const { manager, refresh, callbacks } = setup();
    manager.start([]);
    callbacks.reconnect();
    callbacks.meals();
    await Promise.resolve();
    expect(refresh).toHaveBeenCalledTimes(2);
  });
});
