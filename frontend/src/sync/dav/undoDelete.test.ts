/**
 * @file undoDelete.test.ts
 * @vitest-environment jsdom
 * @description Undo of a delete in the queue: queueDelete answers what its Undo needs (the server's restore for a whole event, the series' held dates for one occurrence or a tail, nothing without a held copy); a delete and its Undo both still queued draw nothing (withoutUndone); and the sender restores a whole event (409 counts as done), patches the dates back for a partial delete, and restores when that patch finds the event gone.
 */
import { ClientResponseError } from 'pocketbase';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CalObject } from '@/api/davTypes';
import { patchEvent } from '@/api/calendarApi';
import { restoreEvent } from '@/api/deletedApi';
import { offlineDb, pendingOps, type QueuedOp } from '../offlineDb';
import { queueDelete, queueRestore } from './operations';
import { withoutUndone } from './optimistic';
import { sendOperation } from './send';

vi.mock('@/api/calendarApi', async (original) => ({ ...(await original<typeof import('@/api/calendarApi')>()), patchEvent: vi.fn(), deleteEvent: vi.fn() }));
vi.mock('@/api/deletedApi', () => ({ restoreEvent: vi.fn() }));

const series: CalObject = {
  id: 'o1', collection: 'fam', href: 'o1.ics', uid: 'u1', etag: '"e1"', level: 'everything', readOnly: false, updated: '', overrides: [],
  master: { summary: 'Football', rrule: 'FREQ=WEEKLY', exdates: [{ dateTime: '2026-11-25T16:45:00', tzid: 'Europe/Amsterdam' }], start: { dateTime: '2026-11-11T16:45:00', tzid: 'Europe/Amsterdam' } },
};
const failure = (status: number) => new ClientResponseError({ status, response: {} });
const op = (target: string, body: unknown, name: QueuedOp['op'] = 'event.restore'): QueuedOp => ({ hlc: '1', op: name, target, body, attempts: 0, nextAt: 0 });

beforeEach(async () => {
  await offlineDb.queue.clear();
  await offlineDb.objects.clear();
  vi.mocked(patchEvent).mockReset();
  vi.mocked(restoreEvent).mockReset();
});

describe('queueDelete', () => {
  it('answers a whole event’s Undo as the server’s restore', async () => {
    expect(await queueDelete('o1', { scope: 'series' })).toEqual({ scope: 'series' });
  });

  it('keeps the series’ dates for one occurrence, and the rule too for a tail', async () => {
    await offlineDb.objects.put(series);
    expect(await queueDelete('o1', { scope: 'occurrence', recurrenceId: '2026-11-18T16:45:00+01:00' })).toEqual({ scope: 'occurrence', dates: { exdates: series.master.exdates } });
    expect(await queueDelete('o1', { scope: 'following', recurrenceId: '2026-11-18T16:45:00+01:00' })).toEqual({ scope: 'following', dates: { exdates: series.master.exdates, rrule: 'FREQ=WEEKLY' } });
  });

  it('offers nothing to undo a partial delete without a held copy', async () => {
    expect(await queueDelete('o1', { scope: 'occurrence', recurrenceId: '2026-11-18T16:45:00+01:00' })).toBeUndefined();
  });
});

describe('withoutUndone', () => {
  it('drops a delete and its Undo while both wait, and leaves the rest', async () => {
    await queueDelete('o1', { scope: 'series' });
    await queueDelete('o2', { scope: 'series' });
    await queueRestore('o1', { scope: 'series' });
    const left = withoutUndone(await pendingOps());
    expect(left.map((o) => `${o.op} ${o.target}`)).toEqual(['event.delete o2']);
  });

  it('keeps an Undo whose delete was sent already', () => {
    expect(withoutUndone([op('o1', { scope: 'series' })])).toHaveLength(1);
  });
});

describe('the sender of Undo', () => {
  it('restores a whole event, and a 409 (back already) is done', async () => {
    vi.mocked(restoreEvent).mockResolvedValueOnce(series);
    expect(await sendOperation(op('o1', { scope: 'series' }))).toEqual({ object: series });
    vi.mocked(restoreEvent).mockRejectedValueOnce(failure(409));
    expect(await sendOperation(op('o1', { scope: 'series' }))).toEqual({});
    expect(patchEvent).not.toHaveBeenCalled();
  });

  it('patches the dates back for a partial delete, without a from', async () => {
    vi.mocked(patchEvent).mockResolvedValueOnce({ object: series, conflicts: [] });
    await sendOperation(op('o1', { scope: 'occurrence', dates: { exdates: [] } }));
    expect(patchEvent).toHaveBeenCalledWith('o1', { scope: 'series', changes: { exdates: { from: undefined, to: [] } } });
    expect(restoreEvent).not.toHaveBeenCalled();
  });

  it('restores when "this and following" from the first deleted the whole event', async () => {
    vi.mocked(patchEvent).mockRejectedValueOnce(failure(404));
    vi.mocked(restoreEvent).mockResolvedValueOnce(series);
    expect(await sendOperation(op('o1', { scope: 'following', dates: { exdates: [], rrule: 'FREQ=WEEKLY' } }))).toEqual({ object: series });
  });

  it('lets another failure through, for the queue to retry or drop', async () => {
    vi.mocked(patchEvent).mockRejectedValueOnce(failure(500));
    await expect(sendOperation(op('o1', { scope: 'occurrence', dates: { exdates: [] } }))).rejects.toBeInstanceOf(ClientResponseError);
    expect(restoreEvent).not.toHaveBeenCalled();
  });
});
