/**
 * @file mailOffline.test.ts
 * @description The mail store with no connection: a list seen before shows its first page from the device when the server cannot be reached; a thread opened before opens from the device, one never opened says it is not on the device; Archive offline takes the row out, queues the write and survives a reload of the list; Move to the Home mailbox and Snooze say "Needs a connection" and queue nothing; the server's answer replaces the device's copy when it is back; a removed thread's copy goes; sign-out empties the device.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { offlineDb } from '@/sync/offlineDb';
import { emptyDeviceMail, loadThread, saveThread } from '@/sync/mail/deviceMail';
import { pendingMailOps } from '@/sync/mail/mailQueue';
import { forgetMail, useMailStore } from './mailStore';
import { useMailOffline } from './mailOffline';

const api = vi.hoisted(() => ({
  acceptFinding: vi.fn(),
  dismissFinding: vi.fn(),
  driftFinding: vi.fn(),
  getDriftUrl: vi.fn(),
  getFolderThreads: vi.fn(),
  getThread: vi.fn(),
  getBox: vi.fn(),
  moveThreadHome: vi.fn(),
  undoThreadHome: vi.fn(),
  setThreadFlags: vi.fn(),
  subscribeMail: vi.fn(),
  threadAction: vi.fn(),
  undoFinding: vi.fn(),
}));
const toast = vi.hoisted(() => ({ toastSuccess: vi.fn(), toastError: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@frameer/components', () => toast);
vi.mock('@/api/calendarApi', () => ({ responseStatus: (e: unknown) => (typeof e === 'object' && e !== null && 'status' in e && typeof e.status === 'number' ? e.status : null) }));

function row(id: string, change: Partial<ThreadRow> = {}): ThreadRow {
  return { id, account: 'a', subject: id, who: id, participants: [], count: 1, unread: true, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false, ...change };
}

const detail = (id: string): ThreadDetail => ({ thread: row(id), messages: [], findings: [], events: [] });
const view = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;
const offlineError = () => Object.assign(new Error('Failed to fetch'), { status: 0 });

function setOnline(online: boolean): void {
  Object.defineProperty(navigator, 'onLine', { value: online, configurable: true });
}

/** Lets the sealed copies that were started without being awaited finish. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 60));

beforeEach(async () => {
  vi.clearAllMocks();
  forgetMail();
  await Promise.all([emptyDeviceMail(), offlineDb.queue.clear()]);
  useMailOffline.getState().setMissing(null);
  api.subscribeMail.mockReturnValue(() => undefined);
  api.getDriftUrl.mockResolvedValue('');
  api.getBox.mockResolvedValue({ threads: [row('a'), row('b')], next: '' });
  api.threadAction.mockResolvedValue(undefined);
});

afterEach(() => setOnline(true));

async function goOffline(): Promise<void> {
  await settle();
  setOnline(false);
  forgetMail();
  api.getBox.mockRejectedValue(offlineError());
  api.getThread.mockRejectedValue(offlineError());
}

describe('reading offline', () => {
  it('shows a list seen before from the device when the server cannot be reached', async () => {
    await useMailStore.getState().show(view);
    await goOffline();
    await useMailStore.getState().show(view);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b']);
    expect(useMailStore.getState().loaded).toBe(true);
    expect(useMailStore.getState().failed).toBe(false);
  });

  it('opens a thread that was opened before, and says a thread never opened is not on the device', async () => {
    api.getThread.mockResolvedValue(detail('a'));
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('a');
    await goOffline();
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('a');
    expect(useMailStore.getState().detail?.thread.id).toBe('a');
    await useMailStore.getState().open(null);
    await useMailStore.getState().open('b');
    expect(useMailStore.getState().detail).toBeNull();
    expect(useMailStore.getState().detailFailed).toBe(true);
    expect(useMailOffline.getState().missing).toBe('b');
  });

  it('replaces the device copy with the server answer when the connection is back', async () => {
    await useMailStore.getState().show(view);
    await goOffline();
    setOnline(true);
    api.getBox.mockResolvedValue({ threads: [row('c')], next: '' });
    await useMailStore.getState().show(view);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['c']);
  });

  it('forgets the copy of a thread the server says is gone', async () => {
    await saveThread(detail('a'));
    api.getThread.mockRejectedValue(Object.assign(new Error('gone'), { status: 404 }));
    await useMailStore.getState().open('a');
    await settle();
    expect(await loadThread('a')).toBeUndefined();
  });

  it('drops the copies of the threads a realtime message removed', async () => {
    await saveThread(detail('a'));
    const stop = useMailStore.getState().start(['acc']);
    const listener = api.subscribeMail.mock.calls[0]?.[1] as (removed: string[]) => void;
    listener(['a']);
    stop();
    await settle();
    expect(await loadThread('a')).toBeUndefined();
  });
});

describe('writing offline', () => {
  it('Archive takes the row out, queues the write, and a reload of the list still shows it archived', async () => {
    await useMailStore.getState().show(view);
    await goOffline();
    await useMailStore.getState().show(view);
    await useMailStore.getState().archive('a');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['b']);
    expect(api.threadAction).not.toHaveBeenCalled();
    expect((await pendingMailOps()).map((op) => op.target)).toEqual(['a']);
    forgetMail();
    await useMailStore.getState().show(view);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['b']);
  });

  it('the star offline shows at once and is queued', async () => {
    await useMailStore.getState().show(view);
    await goOffline();
    await useMailStore.getState().show(view);
    await useMailStore.getState().setFlags('a', { flagged: true });
    expect(useMailStore.getState().rows.find((r) => r.id === 'a')?.flagged).toBe(true);
    expect(api.setThreadFlags).not.toHaveBeenCalled();
    expect(await pendingMailOps()).toHaveLength(1);
  });

  it('Move to the Home mailbox and Snooze say "Needs a connection" and queue nothing', async () => {
    await useMailStore.getState().show(view);
    await goOffline();
    await useMailStore.getState().show(view);
    await useMailStore.getState().moveHome('a');
    await useMailStore.getState().snooze('a', '2026-11-10T07:30:00+01:00', 'tomorrow 07:30');
    expect(toast.toastError).toHaveBeenCalledTimes(2);
    expect(toast.toastError).toHaveBeenCalledWith('Needs a connection');
    expect(api.moveThreadHome).not.toHaveBeenCalled();
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b']);
    expect(await pendingMailOps()).toHaveLength(0);
  });
});
