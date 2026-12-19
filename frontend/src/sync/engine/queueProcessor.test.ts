/**
 * @file queueProcessor.test.ts
 * @description The queue replays writes in the order they were made, pauses on a network failure and keeps the write, pauses on an ended session (401) and keeps every write without counting an attempt, drops a permanent rejection and goes on, waits behind a server error, gives a created event's real id to the writes queued after it, and reports a 200's `conflicts`.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { EventFields } from '@/api/davTypes';
import type { CareQueueBody } from '../careQueue';
import { queueCreate, queueDelete, queueMeal, queuePatch } from '../dav/operations';
import type { SendOutcome } from '../dav/send';
import { enqueue, offlineDb, pendingOps, type QueuedOp } from '../offlineDb';
import { SyncEventEmitter, type SyncEvent } from './events';
import { processQueue, type QueueRunner } from './queueProcessor';
import { resetReplacedIds } from './replacedIds';
import { resetVersions } from './versions';

class ServerError extends Error {
  constructor(
    readonly status: number,
    message = 'error',
  ) {
    super(message);
  }
}

function runnerWith(send: (op: QueuedOp) => Promise<SendOutcome>): { runner: QueueRunner; events: SyncEvent[]; refresh: ReturnType<typeof vi.fn>; later: ReturnType<typeof vi.fn> } {
  const emitter = new SyncEventEmitter();
  const events: SyncEvent[] = [];
  emitter.subscribe((event) => events.push(event));
  const refresh = vi.fn(async () => undefined);
  const later = vi.fn();
  return { runner: { isOnline: () => true, running: { current: false }, emitter, scheduleSync: later, refresh, send }, events, refresh, later };
}

const EVENT: EventFields = { summary: 'Football', start: { dateTime: '2026-11-11T16:45:00', tzid: 'Europe/Amsterdam' } };

beforeEach(async () => {
  await Promise.all([offlineDb.queue.clear(), offlineDb.objects.clear(), offlineDb.windows.clear(), offlineDb.meta.clear()]);
  resetVersions();
  resetReplacedIds();
});

describe('the queue', () => {
  it('sends writes in the order they were made and refetches once, after the last', async () => {
    await queueDelete('o1');
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queueMeal({ date: '2026-11-14', dish: 'Soup', cook: '', verb: 'cooks', anyone: true, noCooking: false, reason: '' });
    const sent: string[] = [];
    const { runner, refresh } = runnerWith(async (op) => {
      sent.push(op.op);
      return {};
    });
    await processQueue(runner);
    expect(sent).toEqual(['event.delete', 'event.patch', 'meal.upsert']);
    expect(await pendingOps()).toHaveLength(0);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('pauses on a network failure, keeps the write and the ones behind it, and retries later', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queuePatch('o2', { to: { summary: 'Training' } });
    const { runner, events, later } = runnerWith(async () => {
      throw new ServerError(0, 'Failed to fetch');
    });
    await processQueue(runner);
    const left = await pendingOps();
    expect(left.map((op) => op.target)).toEqual(['o1', 'o2']);
    expect(left[0]?.attempts).toBe(1);
    expect(left[0]?.nextAt).toBeGreaterThan(Date.now());
    expect(later).toHaveBeenCalledWith(5000);
    expect(events.some((e) => e.type === 'sync-error' && !e.permanent)).toBe(true);
  });

  it('pauses when the session has ended (401), keeps every write and drops none', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queuePatch('o2', { to: { summary: 'Training' } });
    const send = vi.fn(async () => {
      throw new ServerError(401, 'The request requires valid record authorization token.');
    });
    const { runner, events, later, refresh } = runnerWith(send);
    await processQueue(runner);
    expect(send).toHaveBeenCalledTimes(1);
    const left = await pendingOps();
    expect(left.map((op) => op.target)).toEqual(['o1', 'o2']);
    // Not an attempt: the write is due again as soon as the person has signed in.
    expect(left[0]?.attempts).toBe(0);
    expect(left[0]?.nextAt).toBe(0);
    expect(later).not.toHaveBeenCalled();
    expect(refresh).not.toHaveBeenCalled();
    expect(events.some((e) => e.type === 'sync-error' && e.permanent)).toBe(false);
    expect(events).toContainEqual(expect.objectContaining({ type: 'sync-error', permanent: false }));
  });

  it('waits for a write that is not due yet instead of letting later ones overtake it', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queuePatch('o2', { to: { summary: 'Training' } });
    const first = (await pendingOps())[0];
    if (first?.seq !== undefined) await offlineDb.queue.update(first.seq, { nextAt: Date.now() + 60_000 });
    const send = vi.fn(async () => ({}));
    const { runner } = runnerWith(send);
    await processQueue(runner);
    expect(send).not.toHaveBeenCalled();
  });

  it('drops a permanent rejection, tells the person, and sends the writes behind it', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queuePatch('o2', { to: { summary: 'Training' } });
    const sent: string[] = [];
    const { runner, events, refresh } = runnerWith(async (op) => {
      sent.push(op.target);
      if (op.target === 'o1') throw new ServerError(403, 'Forbidden');
      return {};
    });
    await processQueue(runner);
    expect(sent).toEqual(['o1', 'o2']);
    expect(await pendingOps()).toHaveLength(0);
    expect(events.some((e) => e.type === 'sync-error' && e.permanent)).toBe(true);
    // A 403's own text stays on the console; the toast has the app's words.
    expect(events).toContainEqual(expect.objectContaining({ permanent: true, message: 'The server did not take the change and it was dropped. You may not do this.' }));
    expect(refresh).toHaveBeenCalled();
  });

  it('shows the server’s own words for a refusal (422)', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    const { runner, events } = runnerWith(async () => {
      throw new ServerError(422, 'That time is taken.');
    });
    await processQueue(runner);
    expect(events).toContainEqual(expect.objectContaining({ permanent: true, message: 'That time is taken.' }));
  });

  it('keeps the write after a server error and stops, so order holds', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    await queuePatch('o2', { to: { summary: 'Training' } });
    const { runner } = runnerWith(async () => {
      throw new ServerError(500, 'boom');
    });
    await processQueue(runner);
    expect((await pendingOps()).map((op) => op.target)).toEqual(['o1', 'o2']);
  });

  it('gives a created event its real id in the writes queued after it', async () => {
    const temp = await queueCreate({ collection: 'c1', event: EVENT, lanes: [], hue: 'gray' });
    await queuePatch(temp, { to: { summary: 'Training' } });
    const targets: string[] = [];
    const { runner, events } = runnerWith(async (op) => {
      targets.push(op.target);
      return op.op === 'event.create' ? { replaced: { from: op.target, to: 'real1' } } : {};
    });
    await processQueue(runner);
    expect(targets).toEqual([temp, 'real1']);
    expect(events).toContainEqual({ type: 'id-replaced', from: temp, to: 'real1' });
  });

  it('deletes the saved event when the delete is made while its create is still waiting', async () => {
    const temp = await queueCreate({ collection: 'c1', event: EVENT, lanes: [], hue: 'gray' });
    await queueDelete(temp, { scope: 'series' });
    const sent: Array<[string, string]> = [];
    const { runner } = runnerWith(async (op) => {
      sent.push([op.op, op.target]);
      return op.op === 'event.create' ? { replaced: { from: op.target, to: 'real1' } } : {};
    });
    await processQueue(runner);
    expect(sent).toEqual([['event.create', temp], ['event.delete', 'real1']]);
  });

  it('deletes the saved event when the block that asks still names the temporary id of a create already sent', async () => {
    const temp = await queueCreate({ collection: 'c1', event: EVENT, lanes: [], hue: 'gray' });
    const { runner } = runnerWith(async (op) => (op.op === 'event.create' ? { replaced: { from: op.target, to: 'real1' } } : {}));
    await processQueue(runner);
    // The row on screen was drawn before the swap: it still says `temp`.
    await queuePatch(temp, { to: { summary: 'Training' } });
    await queueDelete(temp, { scope: 'series' });
    expect((await pendingOps()).map((op) => [op.op, op.target])).toEqual([['event.patch', 'real1'], ['event.delete', 'real1']]);
  });

  it('sends a check-in queued offline with the time it was pressed, once the connection is back', async () => {
    const pressed = new Date('2026-11-11T06:57:00Z');
    const body: CareQueueBody = { legs: ['r:a:2026-11-11:drop'], at: pressed.toISOString() };
    await enqueue({ hlc: '0', op: 'care.checkin', target: body.legs.join(','), body });
    const sent: unknown[] = [];
    let online = false;
    const first = runnerWith(async () => {
      throw new ServerError(0, 'Failed to fetch');
    });
    await processQueue(first.runner);
    expect(await pendingOps()).toHaveLength(1);
    online = true;
    const [queued] = await pendingOps();
    if (queued?.seq !== undefined) await offlineDb.queue.update(queued.seq, { nextAt: 0 });
    const second = runnerWith(async (op) => {
      if (online) sent.push(op.body);
      return {};
    });
    await processQueue(second.runner);
    expect(sent).toEqual([{ legs: ['r:a:2026-11-11:drop'], at: pressed.toISOString() }]);
    expect(await pendingOps()).toHaveLength(0);
  });

  it('reports the conflicts of a 200 so the view can say who changed what', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    const { runner, events } = runnerWith(async () => ({ conflicts: ['summary'] }));
    await processQueue(runner);
    expect(events).toContainEqual({ type: 'conflicts', objectId: 'o1', fields: ['summary'] });
  });

  it('does nothing while offline', async () => {
    await queuePatch('o1', { to: { summary: 'Training' } });
    const send = vi.fn(async () => ({}));
    const { runner } = runnerWith(send);
    await processQueue({ ...runner, isOnline: () => false });
    expect(send).not.toHaveBeenCalled();
    expect(await pendingOps()).toHaveLength(1);
  });
});
