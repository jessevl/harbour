/**
 * @vitest-environment jsdom
 * @file mailStoreFlow.test.ts
 * @description The mail store as a mail client works: each action that takes a thread out of the list tells the page with the list as it was (so it opens the next one), Spam and Trash offer Undo that puts the thread back where it came from without a toast of its own, a mute that takes the row off its chip says so with Undo (and one that does not stays quiet), mute, a chip and Wake now say "Needs a connection" offline without asking the server, and Show older mail that fails says so. A list the server read before an archive was done does not bring its row back, and one that failed does.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { onThreadsLeave, type Leaving } from './mailLeave';
import { useMailAccountsStore } from './mailAccountsStore';
import { forgetMail, useMailStore } from './mailStore';

const api = vi.hoisted(() => ({
  getDriftUrl: vi.fn(),
  getFolderThreads: vi.fn(),
  getThread: vi.fn(),
  getBody: vi.fn(() => Promise.resolve({})),
  getBox: vi.fn(),
  moveThreadHome: vi.fn(),
  undoThreadHome: vi.fn(),
  setThreadFlags: vi.fn(),
  subscribeMail: vi.fn(() => () => undefined),
  threadAction: vi.fn(),
}));
const toast = vi.hoisted(() => {
  const removeToast = vi.fn();
  return { toastSuccess: vi.fn<(message: string, undo?: () => void) => string>(() => 'toast-1'), toastError: vi.fn(), removeToast, useToastStore: { getState: () => ({ removeToast }) } };
});
vi.mock('@/api/mailApi', () => api);
vi.mock('@frameer/components', () => toast);

function row(id: string, change: Partial<ThreadRow> = {}): ThreadRow {
  return { id, account: 'a', subject: id, who: id, participants: [], count: 1, unread: false, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false, ...change };
}
const answer = (...threads: ThreadRow[]) => ({ threads, next: '' });
const ids = () => useMailStore.getState().rows.map((r) => r.id);
const inbox = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;

let left: Leaving[] = [];
let stop: () => void = () => undefined;

beforeEach(() => {
  vi.clearAllMocks();
  forgetMail();
  left = [];
  stop = onThreadsLeave((leaving) => left.push(leaving));
  api.getBox.mockResolvedValue(answer(row('a'), row('b'), row('c')));
  api.threadAction.mockResolvedValue(undefined);
  useMailAccountsStore.setState({ folders: {} });
});

afterEach(() => {
  stop();
  vi.unstubAllGlobals();
});

describe('threads that leave', () => {
  it('tells the page which thread left and the list as it was, for Archive, a move and Snooze', async () => {
    await useMailStore.getState().show(inbox);
    void useMailStore.getState().archive('b');
    // The page is told once the toast has been painted (the heavy part waits for it).
    await vi.waitFor(() => expect(left).toHaveLength(1));
    expect(left[0]?.ids).toEqual(['b']);
    expect(left[0]?.before.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    await useMailStore.getState().show(inbox);
    void useMailStore.getState().move('a', { to: 'trash' });
    void useMailStore.getState().snooze('c', '2026-11-10T07:30:00+01:00', 'tomorrow 07:30');
    await vi.waitFor(() => expect(left.map((l) => l.ids[0])).toEqual(['b', 'a', 'c']));
  });

  it('takes the row and the open thread off the screen at once and tells the page after the paint', async () => {
    document.body.innerHTML = '<ul><li data-thread="b"></li></ul><article data-open-thread="b"></article>';
    await useMailStore.getState().show(inbox);
    void useMailStore.getState().archive('b');
    // In the press's own frame: marked as leaving (hidden), still in the rows (the render of the list without it waits for the toast's paint), the page not yet told.
    expect(document.querySelectorAll('[data-leaving]')).toHaveLength(2);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(left).toHaveLength(0);
    await vi.waitFor(() => expect(left).toHaveLength(1));
    document.body.innerHTML = '';
  });

  it('pushes the Archived toast in the press itself, before the row is marked as leaving and before anything awaits (one first frame for both)', async () => {
    document.body.innerHTML = '<ul><li data-thread="b"></li></ul>';
    await useMailStore.getState().show(inbox);
    let markedWhenToasted: boolean | null = null;
    toast.toastSuccess.mockImplementationOnce(() => {
      markedWhenToasted = document.querySelector('[data-leaving]') !== null;
      return 'toast-1';
    });
    void useMailStore.getState().archive('b');
    // Synchronously, with no await between the press and the toast: and the mark follows in the same task.
    expect(toast.toastSuccess).toHaveBeenCalledWith('Archived', expect.any(Function));
    expect(markedWhenToasted).toBe(false);
    expect(document.querySelectorAll('[data-leaving]')).toHaveLength(1);
    await vi.waitFor(() => expect(left).toHaveLength(1));
    document.body.innerHTML = '';
  });

  it('tells nothing for a star or a read mark', async () => {
    await useMailStore.getState().show(inbox);
    api.setThreadFlags.mockResolvedValue(row('a', { flagged: true }));
    await useMailStore.getState().setFlags('a', { flagged: true });
    expect(left).toEqual([]);
  });
});

describe('a list read while a thread leaves', () => {
  it('does not put the archived row back, whichever answer comes first', async () => {
    await useMailStore.getState().show(inbox);
    const seen: string[][] = [];
    const stopWatching = useMailStore.subscribe((s) => void seen.push(s.rows.map((r) => r.id)));
    let archived: () => void = () => undefined;
    api.threadAction.mockReturnValue(new Promise<void>((resolve) => (archived = resolve)));
    void useMailStore.getState().archive('b');
    await vi.waitFor(() => expect(ids()).toEqual(['a', 'c']));
    // Reading a mail (or a realtime change) reads the list again; the provider is not done, so the answer still holds the row.
    await useMailStore.getState().refresh();
    expect(ids()).toEqual(['a', 'c']);
    // One asked for before the end and answered after it.
    let late: (value: unknown) => void = () => undefined;
    api.getBox.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const old = useMailStore.getState().refresh();
    api.getBox.mockResolvedValue(answer(row('a'), row('c')));
    archived();
    await vi.waitFor(() => expect(api.getBox).toHaveBeenCalledTimes(4));
    late(answer(row('a'), row('b'), row('c')));
    await old;
    expect(ids()).toEqual(['a', 'c']);
    // Once gone it never came back.
    const gone = seen.findIndex((list) => !list.includes('b'));
    expect(seen.slice(gone).every((list) => !list.includes('b'))).toBe(true);
    stopWatching();
  });

  it('shows the thread again after Undo, and after an archive that failed', async () => {
    await useMailStore.getState().show(inbox);
    await useMailStore.getState().archive('b');
    await useMailStore.getState().unarchive('b');
    expect(ids()).toEqual(['a', 'b', 'c']);
    api.threadAction.mockRejectedValueOnce(Object.assign(new Error('no'), { status: 502 }));
    await useMailStore.getState().archive('b');
    expect(ids()).toEqual(['a', 'b', 'c']);
    await useMailStore.getState().refresh();
    expect(ids()).toEqual(['a', 'b', 'c']);
  });
});

describe('Undo of Spam and Trash', () => {
  it('offers Undo for Trash that puts Inbox mail back in the Inbox, quietly', async () => {
    await useMailStore.getState().show(inbox);
    api.getBox.mockResolvedValue(answer(row('a'), row('c')));
    await useMailStore.getState().move('b', { to: 'trash' });
    expect(toast.toastSuccess).toHaveBeenCalledWith('Moved to Trash', expect.any(Function));
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    toast.toastSuccess.mockClear();
    undo();
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenLastCalledWith('b', 'move', { to: 'inbox' }));
    expect(toast.toastSuccess).not.toHaveBeenCalled();
  });

  it('puts mail moved to Spam from a folder back in that folder', async () => {
    useMailAccountsStore.setState({ folders: { a: [{ id: 'f9', account: 'a', path: 'School', name: 'School', role: '', indexed: true, count: 0, parent: '' }] } });
    api.getFolderThreads.mockResolvedValue(answer(row('x', { inbox: false, folders: [''] })));
    await useMailStore.getState().show({ kind: 'folder', folder: 'f9' });
    api.getFolderThreads.mockResolvedValue(answer());
    await useMailStore.getState().move('x', { to: 'spam' });
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    undo();
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenLastCalledWith('x', 'move', { folder: 'f9' }));
  });

  it('offers Undo for a move to a folder, and Undo (the z key) moves the thread back, quietly', async () => {
    useMailAccountsStore.setState({ folders: { a: [{ id: 'f9', account: 'a', path: 'School', name: 'School', role: '', indexed: true, count: 0, parent: '' }] } });
    await useMailStore.getState().show(inbox);
    await useMailStore.getState().move('b', { folder: 'f9', name: 'School' });
    expect(toast.toastSuccess).toHaveBeenCalledWith('Moved to School', expect.any(Function));
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    toast.toastSuccess.mockClear();
    undo();
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenLastCalledWith('b', 'move', { to: 'inbox' }));
    expect(toast.toastSuccess).not.toHaveBeenCalled();
  });

  it('shows the toast before the server answers and takes it away when the server refuses', async () => {
    await useMailStore.getState().show(inbox);
    let refuse: (reason: Error) => void = () => undefined;
    api.threadAction.mockReturnValueOnce(new Promise((_, reject) => (refuse = reject)));
    const pending = useMailStore.getState().move('b', { to: 'trash' });
    expect(toast.toastSuccess).toHaveBeenCalledWith('Moved to Trash', expect.any(Function));
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenCalled());
    refuse(new Error('502'));
    await pending;
    expect(toast.removeToast).toHaveBeenCalledWith('toast-1');
  });
});

describe('mute', () => {
  it('says Muted with Undo when the row leaves the list (under Updates now), and Undo unmutes', async () => {
    await useMailStore.getState().show(inbox);
    api.getBox.mockResolvedValue(answer(row('a'), row('c')));
    await useMailStore.getState().setMuted('b', true);
    expect(api.threadAction).toHaveBeenCalledWith('b', 'mute', { muted: true });
    expect(toast.toastSuccess).toHaveBeenCalledWith('Muted', expect.any(Function));
    expect(left.map((l) => l.ids)).toEqual([['b']]);
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    undo();
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenLastCalledWith('b', 'mute', { muted: false }));
  });

  it('stays quiet when the row stays in the list', async () => {
    await useMailStore.getState().show(inbox);
    await useMailStore.getState().setMuted('b', true);
    expect(toast.toastSuccess).not.toHaveBeenCalled();
    expect(left).toEqual([]);
  });
});

describe('offline', () => {
  it('says "Needs a connection" for mute, a move to Updates or back and Wake now, and asks nothing', async () => {
    vi.stubGlobal('navigator', { onLine: false });
    await useMailStore.getState().setMuted('a', true);
    await useMailStore.getState().moveChip('a', 'updates', false);
    await useMailStore.getState().unsnooze('a');
    expect(api.threadAction).not.toHaveBeenCalled();
    expect(toast.toastError.mock.calls.map((c) => c[0])).toEqual(['Needs a connection', 'Needs a connection', 'Needs a connection']);
  });

  it('says "Needs a connection" when the connection drops during the request', async () => {
    api.threadAction.mockRejectedValue(Object.assign(new TypeError('Failed to fetch'), { status: 0 }));
    await useMailStore.getState().setMuted('a', true);
    expect(toast.toastError).toHaveBeenLastCalledWith('Needs a connection');
  });
});

describe('Show older mail', () => {
  it('says so when the next page could not be loaded, and can be asked again', async () => {
    api.getBox.mockResolvedValue({ threads: [row('a')], next: 'cursor' });
    await useMailStore.getState().show(inbox);
    api.getBox.mockRejectedValueOnce(new Error('500'));
    await useMailStore.getState().loadMore();
    expect(toast.toastError).toHaveBeenCalledWith('Older mail could not be loaded. Try again in a moment.');
    expect(useMailStore.getState().loadingMore).toBe(false);
    api.getBox.mockResolvedValueOnce({ threads: [row('b')], next: '' });
    await useMailStore.getState().loadMore();
    expect(ids()).toEqual(['a', 'b']);
  });
});
