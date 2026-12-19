/**
 * @file deviceOwner.test.ts
 * @description The device belongs to one person: everything the web app keeps for A (cards, calendar windows, dinners, answers, the write queue, sealed mail, the meta values) is gone when B claims the device, when data of no known owner is found, and on sign-out; the same person keeps it; the writes not sent stay for the same person after an expired session and are never sent as someone else; a new person on the device ends the previous person's push subscription in this browser.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CalObject, Meal, RangeAnswer } from '@/api/davTypes';
const drop = vi.hoisted(() => vi.fn(async () => undefined));
vi.mock('./browserPush', () => ({ dropBrowserPush: drop }));

import { claimDevice, releaseDevice, unsentChanges } from './deviceOwner';
import { saveBox, loadBoxAnswer } from './mail/deviceMail';
import { enqueue, offlineDb, pendingOps, setQueueOwner } from './offlineDb';

const card = { id: 'c1', book: 'mine', folder: '', sortName: 'secret jelle card' } as never;

/** Everything the device could hold for a person. */
async function seed(): Promise<void> {
  await offlineDb.cards.put(card);
  await offlineDb.books.put({ id: 'mine', modseq: 3, ruleEpoch: 1 });
  await offlineDb.windows.put({ key: 'w1', version: '1', fetchedAt: 1, payload: {} as RangeAnswer });
  await offlineDb.objects.put({ id: 'o1', collection: 'cal' } as CalObject);
  await offlineDb.meals.put({ id: 'm1', date: '2026-11-09' } as Meal);
  await offlineDb.answers.put({ key: 'household', version: '', body: {}, fetchedAt: 1 });
  await offlineDb.meta.put({ key: 'warmedOn', value: '2026-11-09' });
  await enqueue({ hlc: 'x', op: 'card.delete', target: 'c1', body: null });
  await saveBox('box:inbox:all', { rows: [], next: '' });
}

async function counts(): Promise<Record<string, number>> {
  const out: Record<string, number> = {};
  for (const table of offlineDb.tables) out[table.name] = await table.count();
  return out;
}

beforeEach(async () => {
  setQueueOwner(null);
  await Promise.all(offlineDb.tables.map((t) => t.clear()));
});

describe('a device belongs to one person', () => {
  it('shows B none of what A left: every table is empty after B signs in', async () => {
    await claimDevice('jelle');
    await seed();
    expect((await counts()).cards).toBe(1);
    expect((await counts()).mailBoxes).toBe(1);
    await claimDevice('nina');
    const after = await counts();
    for (const [name, n] of Object.entries(after)) if (name !== 'meta') expect(n, name).toBe(0);
    // The owner marker is the only record left.
    expect(await offlineDb.meta.toArray()).toEqual([{ key: 'owner', value: 'nina' }]);
    expect(await offlineDb.cards.toArray()).toEqual([]);
    expect(await loadBoxAnswer('box:inbox:all')).toBeUndefined();
    expect(await unsentChanges()).toBe(0);
  });

  it('keeps everything for the same person', async () => {
    await claimDevice('jelle');
    await seed();
    await claimDevice('jelle');
    expect((await counts()).cards).toBe(1);
    expect((await counts()).queue).toBe(1);
    expect(await loadBoxAnswer('box:inbox:all')).toBeDefined();
  });

  it('empties data of no known owner (kept before owners existed)', async () => {
    await seed();
    await claimDevice('jelle');
    expect(await counts()).toMatchObject({ cards: 0, windows: 0, queue: 0, answers: 0 });
  });

  it('empties every table on sign-out', async () => {
    await claimDevice('jelle');
    await seed();
    await releaseDevice();
    expect(Object.values(await counts()).every((n) => n === 0)).toBe(true);
  });

  it('after an expired session keeps the writes not sent for the same person, and drops them for another', async () => {
    await claimDevice('jelle');
    await seed();
    await releaseDevice(true);
    expect(await counts()).toMatchObject({ cards: 0, windows: 0, answers: 0, mailBoxes: 0, queue: 1 });
    await claimDevice('jelle');
    expect(await unsentChanges()).toBe(1);

    await releaseDevice(true);
    await claimDevice('nina');
    expect(await unsentChanges()).toBe(0);
    expect((await counts()).queue).toBe(0);
  });

  it('ends the previous person’s push subscription in this browser when someone else claims the device, not for the same person', async () => {
    await claimDevice('jelle');
    drop.mockClear();
    await claimDevice('jelle');
    expect(drop).not.toHaveBeenCalled();
    await releaseDevice(true);
    await claimDevice('nina');
    expect(drop).toHaveBeenCalledExactlyOnceWith(false);
  });

  it('stamps a write with its owner and never offers it to anyone else', async () => {
    await claimDevice('jelle');
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    expect((await offlineDb.queue.toArray())[0]?.owner).toBe('jelle');
    setQueueOwner('nina');
    expect(await pendingOps()).toEqual([]);
    expect(await unsentChanges()).toBe(0);
  });
});
