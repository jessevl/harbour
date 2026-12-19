/**
 * @file mailQueue.test.ts
 * @description Mail writes made offline: with no connection (or a failed fetch, or a session that ended) Archive, put back, move and the star or read mark are queued in order and not sent; a write behind a waiting one for the same thread queues too; a reload draws them (the thread is gone from the Inbox, starred, read); the queue replays them with the calls the online path makes and tells the lists; a real refusal is not queued; sign-out forgets them.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { SyncEventEmitter } from '../engine/events';
import { processQueue, type QueueRunner } from '../engine/queueProcessor';
import { sendOperation } from '../dav/send';
import { offlineDb, pendingOps } from '../offlineDb';

const api = vi.hoisted(() => ({ threadAction: vi.fn(), setThreadFlags: vi.fn() }));
vi.mock('@/api/mailApi', () => api);

const { applyMailQueue, clearMailOps, onMailOpSent, pendingMailOps, queueThreadAction, sendOrQueue } = await import('./mailQueue');

function row(id: string, change: Partial<ThreadRow> = {}): ThreadRow {
  return { id, account: 'a', subject: id, who: id, participants: [], count: 1, unread: true, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false, ...change };
}

function setOnline(online: boolean): void {
  Object.defineProperty(navigator, 'onLine', { value: online, configurable: true });
}

beforeEach(async () => {
  vi.clearAllMocks();
  await offlineDb.queue.clear();
  api.threadAction.mockResolvedValue(undefined);
  api.setThreadFlags.mockResolvedValue(row('t1', { flagged: true }));
});

afterEach(() => setOnline(true));

describe('writes made offline', () => {
  it('queues archive, star and move in order when the browser is offline, and sends nothing', async () => {
    setOnline(false);
    expect((await sendOrQueue('t1', { kind: 'archive' })).queued).toBe(true);
    expect((await sendOrQueue('t2', { kind: 'flags', flagged: true })).queued).toBe(true);
    expect((await sendOrQueue('t3', { kind: 'move', folder: 'f1' })).queued).toBe(true);
    expect(api.threadAction).not.toHaveBeenCalled();
    expect((await pendingMailOps()).map((op) => [op.op, op.target, (op.body as { kind: string }).kind])).toEqual([
      ['mail.thread.action', 't1', 'archive'],
      ['mail.thread.action', 't2', 'flags'],
      ['mail.thread.action', 't3', 'move'],
    ]);
  });

  it('queues when the request fails with no network, but not on a real refusal', async () => {
    api.threadAction.mockRejectedValueOnce(Object.assign(new Error('Failed to fetch'), { status: 0 }));
    expect((await sendOrQueue('t1', { kind: 'archive' })).queued).toBe(true);
    await offlineDb.queue.clear();
    api.threadAction.mockRejectedValueOnce(Object.assign(new Error('nope'), { status: 502 }));
    await expect(sendOrQueue('t1', { kind: 'archive' })).rejects.toThrow('nope');
    expect(await pendingMailOps()).toHaveLength(0);
  });

  it('queues when the session has ended (401): the change waits for the same person to sign in again', async () => {
    api.threadAction.mockRejectedValueOnce(Object.assign(new Error('expired'), { status: 401 }));
    expect((await sendOrQueue('t1', { kind: 'archive' })).queued).toBe(true);
    expect(await pendingMailOps()).toHaveLength(1);
  });

  it('sends at once when online, and queues behind a write of the same thread that still waits', async () => {
    const sent = await sendOrQueue('t1', { kind: 'archive' });
    expect(sent.queued).toBe(false);
    expect(api.threadAction).toHaveBeenCalledWith('t1', 'archive');
    await queueThreadAction('t2', { kind: 'flags', seen: true });
    expect((await sendOrQueue('t2', { kind: 'flags', flagged: true })).queued).toBe(true);
    expect(api.setThreadFlags).not.toHaveBeenCalled();
  });
});

describe('drawn while they wait', () => {
  it('takes an archived or moved thread out of the Inbox and shows the star and the read mark', async () => {
    await queueThreadAction('t1', { kind: 'archive' });
    await queueThreadAction('t2', { kind: 'flags', flagged: true, seen: true });
    await queueThreadAction('t3', { kind: 'move', folder: 'f1' });
    const ops = await pendingMailOps();
    const shown = applyMailQueue([row('t1'), row('t2'), row('t3'), row('t4')], ops, { kind: 'box', box: 'inbox' });
    expect(shown.map((r) => r.id)).toEqual(['t2', 't4']);
    expect(shown[0]).toMatchObject({ flagged: true, unread: false });
  });

  it('does not take a thread out of the list it was moved into', async () => {
    await queueThreadAction('t1', { kind: 'archive' });
    await queueThreadAction('t2', { kind: 'move', folder: 'f1' });
    const ops = await pendingMailOps();
    expect(applyMailQueue([row('t1'), row('t2')], ops, { kind: 'box', box: 'archive' }).map((r) => r.id)).toEqual(['t1']);
    expect(applyMailQueue([row('t1'), row('t2')], ops, { kind: 'folder', folder: 'f1' }).map((r) => r.id)).toEqual(['t2']);
  });
});

describe('replay', () => {
  it('sends the waiting writes in order with the online calls, tells the lists, and empties the queue', async () => {
    setOnline(false);
    await sendOrQueue('t1', { kind: 'archive' });
    await sendOrQueue('t2', { kind: 'flags', flagged: true });
    await sendOrQueue('t3', { kind: 'move', to: 'trash' });
    setOnline(true);
    const told = vi.fn();
    const stop = onMailOpSent(told);
    const emitter = new SyncEventEmitter();
    const runner: QueueRunner = { isOnline: () => true, running: { current: false }, emitter, scheduleSync: vi.fn(), refresh: async () => undefined, send: sendOperation };
    await processQueue(runner);
    stop();
    expect(api.threadAction.mock.calls).toEqual([
      ['t1', 'archive'],
      ['t3', 'move', { to: 'trash' }],
    ]);
    expect(api.setThreadFlags).toHaveBeenCalledWith('t2', { flagged: true });
    expect(told).toHaveBeenCalledTimes(3);
    expect(await pendingOps()).toHaveLength(0);
  });

  it('forgets the waiting writes at sign-out', async () => {
    await queueThreadAction('t1', { kind: 'archive' });
    await clearMailOps();
    expect(await pendingMailOps()).toHaveLength(0);
  });
});
