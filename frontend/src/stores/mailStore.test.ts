/**
 * @file mailStore.test.ts
 * @description The mail store: the Inbox loads without Updates with what its Updates row says, Updates loads as its own list and keeps no Updates row, Archive takes the row out at once and offers Undo (a toast whose Undo moves the thread back), a failed Archive puts the row back where it was, a move to a folder leaves the list, Move to Home mailbox and Block sender take the row out, offer Undo (Block's deletes its rule and moves the thread back) and put the row back on a refusal, a move to Updates or back sends "always", the star and read state show at once, go to the server and come back on a refusal, a view or a thread seen before shows at once from memory (12 views, 30 threads) while it is asked for again, a finding's accept replaces it from the server's answer and reads the thread again (so the rollup follows), and opening a thread that is not there says so.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { forgetMail, KEPT_THREADS, KEPT_VIEWS, useMailStore, type MailView } from './mailStore';

const api = vi.hoisted(() => ({
  acceptFinding: vi.fn(),
  dismissFinding: vi.fn(),
  driftFinding: vi.fn(),
  getDriftUrl: vi.fn(),
  getFolderThreads: vi.fn(),
  getThread: vi.fn(),
  getBody: vi.fn(() => Promise.resolve({})),
  getBox: vi.fn(),
  moveThreadHome: vi.fn(),
  blockSender: vi.fn(),
  deleteRule: vi.fn(),
  undoThreadHome: vi.fn(),
  setThreadFlags: vi.fn(),
  subscribeMail: vi.fn(() => () => undefined),
  threadAction: vi.fn(),
  undoFinding: vi.fn(),
}));
const toast = vi.hoisted(() => {
  const removeToast = vi.fn();
  return { toastSuccess: vi.fn<(message: string, undo?: () => void) => string>(() => 'toast-1'), toastError: vi.fn(), removeToast, useToastStore: { getState: () => ({ removeToast }) } };
});

vi.mock('@/api/mailApi', () => api);
vi.mock('@frameer/components', () => toast);
const status = vi.hoisted(() => ({ responseStatus: vi.fn((): number | null => null) }));
vi.mock('@/api/calendarApi', () => status);

function row(id: string, change: Partial<ThreadRow> = {}): ThreadRow {
  return { id, account: 'a', subject: id, who: id, participants: [], count: 1, unread: true, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false, ...change };
}

function boxAnswer(ids: string[]) {
  return { threads: ids.map((id) => row(id)), next: '' };
}

const view = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;

function detail(findingState: 'offered' | 'accepted', count = 1): ThreadDetail {
  const finding = (id: string) => ({ id, thread: 't1', message: 'm', kind: 'event' as const, state: findingState, confidence: 1, evidence: '', event: null, invite: null, ics: null, match: null, result: findingState === 'accepted' ? { kind: 'event', with: [], objects: [] } : null, drift: null, supersededBy: null });
  return {
    thread: row('t1'),
    messages: [],
    findings: Array.from({ length: count }, (_, i) => finding(i === 0 ? 'f1' : `f${i + 1}`)),
    events: [],
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  forgetMail();
  status.responseStatus.mockReturnValue(null);
  api.getBox.mockResolvedValue(boxAnswer(['a', 'b', 'c']));
  api.threadAction.mockResolvedValue(undefined);
});

describe('the list', () => {
  it('loads the Inbox without Updates, with what its Updates row says', async () => {
    const updates = { count: 4, unread: 2, threads: [row('u')] };
    api.getBox.mockResolvedValue({ ...boxAnswer(['a', 'b', 'c']), updates });
    await useMailStore.getState().show(view);
    expect(api.getBox).toHaveBeenCalledWith('inbox', 'inbox', '');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(useMailStore.getState().updates).toEqual(updates);
    expect(useMailStore.getState().loaded).toBe(true);
  });

  it('loads Updates as a list of its own, without an Updates row, and the Inbox comes back from memory with its row', async () => {
    api.getBox.mockResolvedValue({ ...boxAnswer(['a', 'b', 'c']), updates: { count: 1, unread: 1, threads: [row('u')] } });
    await useMailStore.getState().show(view);
    api.getBox.mockResolvedValue(boxAnswer(['u']));
    await useMailStore.getState().show({ ...view, chip: 'updates' });
    expect(api.getBox).toHaveBeenLastCalledWith('inbox', 'updates', '');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['u']);
    expect(useMailStore.getState().updates).toBeNull();
    api.getBox.mockReturnValue(new Promise(() => undefined));
    void useMailStore.getState().show(view);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(useMailStore.getState().updates?.count).toBe(1);
  });
});

describe('Archive', () => {
  it('puts the toast up first and takes the row out of the list after its paint, then offers Undo', async () => {
    await useMailStore.getState().show(view);
    api.getBox.mockResolvedValue(boxAnswer(['a', 'c']));
    const pending = useMailStore.getState().archive('b');
    // The press's own frame carries the toast and the row's hiding; the list without the row (a render of every row) follows the paint.
    expect(toast.toastSuccess).toHaveBeenCalledWith('Archived', expect.any(Function));
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    await pending;
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'c']);
    expect(api.threadAction).toHaveBeenCalledWith('b', 'archive');
    expect(toast.toastSuccess).toHaveBeenCalledWith('Archived', expect.any(Function));
  });

  it('moves the thread back when the toast’s Undo is pressed', async () => {
    await useMailStore.getState().show(view);
    await useMailStore.getState().archive('b');
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    api.getBox.mockResolvedValue(boxAnswer(['a', 'b', 'c']));
    undo();
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenCalledWith('b', 'unarchive'));
    await vi.waitFor(() => expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']));
  });

  it('puts the row back where it was when the server refuses', async () => {
    await useMailStore.getState().show(view);
    api.threadAction.mockRejectedValue(new Error('502'));
    await useMailStore.getState().archive('b');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(toast.toastError).toHaveBeenCalled();
    // The toast was up before the server answered; the refusal takes it away again.
    expect(toast.removeToast).toHaveBeenCalledWith('toast-1');
  });
});

describe('Move to Home mailbox', () => {
  it('takes the row out at once and offers Undo, which sends the move token', async () => {
    await useMailStore.getState().show(view);
    api.moveThreadHome.mockResolvedValue({ thread: 'b', moved: 2, undo: 'tok' });
    api.getBox.mockResolvedValue(boxAnswer(['a', 'c']));
    const pending = useMailStore.getState().moveHome('b');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'c']);
    await pending;
    expect(api.moveThreadHome).toHaveBeenCalledWith('b');
    expect(toast.toastSuccess).toHaveBeenCalledWith('Moved to the Home mailbox', expect.any(Function));
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    api.getBox.mockResolvedValue(boxAnswer(['a', 'b', 'c']));
    undo();
    await vi.waitFor(() => expect(api.undoThreadHome).toHaveBeenCalledWith('b', 'tok'));
    await vi.waitFor(() => expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']));
  });

  it('puts the row back and says so when the move fails', async () => {
    await useMailStore.getState().show(view);
    api.moveThreadHome.mockRejectedValue(new Error('409'));
    await useMailStore.getState().moveHome('b');
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(toast.toastError).toHaveBeenCalled();
    expect(toast.toastSuccess).not.toHaveBeenCalled();
  });
});

describe('Block sender', () => {
  const zoe = { address: 'zoe@x.test', name: 'Zoe' };

  it('takes the row out at once and offers Undo, which deletes the rule and puts the thread back', async () => {
    await useMailStore.getState().show(view);
    api.blockSender.mockResolvedValue({ thread: row('b', { inbox: false }), rule: { id: 'r9' } });
    api.getBox.mockResolvedValue(boxAnswer(['a', 'c']));
    const pending = useMailStore.getState().block('b', zoe);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'c']);
    await pending;
    expect(api.blockSender).toHaveBeenCalledWith('b', 'zoe@x.test');
    expect(toast.toastSuccess).toHaveBeenCalledWith('Blocked Zoe. Their mail goes to Spam.', expect.any(Function));
    const undo = toast.toastSuccess.mock.calls[0]?.[1] as () => void;
    undo();
    await vi.waitFor(() => expect(api.deleteRule).toHaveBeenCalledWith('r9'));
    await vi.waitFor(() => expect(api.threadAction).toHaveBeenCalledWith('b', 'move', { to: 'inbox' }));
  });

  it('puts the row back and says so when the block fails', async () => {
    await useMailStore.getState().show(view);
    api.blockSender.mockRejectedValue(new Error('400'));
    await useMailStore.getState().block('b', zoe);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(toast.toastError).toHaveBeenCalledWith('Zoe could not be blocked. Nothing was changed.');
    expect(toast.toastSuccess).not.toHaveBeenCalled();
  });
});

describe('moves, chips and flags', () => {
  it('takes a thread moved to a folder out of the list and says where it went', async () => {
    await useMailStore.getState().show(view);
    api.getBox.mockResolvedValue(boxAnswer(['a', 'c']));
    const pending = useMailStore.getState().move('b', { folder: 'f9', name: 'School' });
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    await pending;
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'c']);
    expect(api.threadAction).toHaveBeenCalledWith('b', 'move', { folder: 'f9' });
    expect(toast.toastSuccess).toHaveBeenCalledWith('Moved to School', expect.any(Function));
  });

  it('moves to Spam by role, and puts the row back when the provider refuses', async () => {
    await useMailStore.getState().show(view);
    api.threadAction.mockRejectedValue(new Error('502'));
    await useMailStore.getState().move('b', { to: 'spam' });
    expect(api.threadAction).toHaveBeenCalledWith('b', 'move', { to: 'spam' });
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(toast.toastError).toHaveBeenCalled();
  });

  it('takes a row moved to Updates off the Inbox at once, and puts it back when the server refuses', async () => {
    await useMailStore.getState().show(view);
    let refuse: (error: Error) => void = () => undefined;
    api.threadAction.mockReturnValueOnce(new Promise((_, reject) => (refuse = reject)));
    const moving = useMailStore.getState().moveChip('b', 'updates', false);
    await vi.waitFor(() => expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'c']));
    refuse(new Error('nope'));
    expect(await moving).toBe(false);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
  });

  it('sends "always" with a chip move only when asked', async () => {
    await useMailStore.getState().moveChip('a', 'updates', true);
    expect(api.threadAction).toHaveBeenLastCalledWith('a', 'chip', { chip: 'updates', always: true });
    await useMailStore.getState().moveChip('a', 'inbox', false);
    expect(api.threadAction).toHaveBeenLastCalledWith('a', 'chip', { chip: 'inbox' });
  });

  it('stars and marks unread through the thread flags', async () => {
    api.setThreadFlags.mockResolvedValue(row('a', { flagged: true }));
    await useMailStore.getState().setFlags('a', { flagged: true });
    expect(api.setThreadFlags).toHaveBeenLastCalledWith('a', { flagged: true });
    await useMailStore.getState().setFlags('a', { seen: false });
    expect(api.setThreadFlags).toHaveBeenLastCalledWith('a', { seen: false });
  });
});

describe('the star', () => {
  const starred = (id: string) => useMailStore.getState().rows.find((r) => r.id === id)?.flagged;

  it('flips the row and the open thread at once and keeps the server’s answer, without reading the list again', async () => {
    api.getBox.mockResolvedValue({ threads: [row('t1'), row('b')], next: '' });
    api.getThread.mockResolvedValue(detail('offered'));
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('t1');
    let answer: (r: ThreadRow) => void = () => undefined;
    api.setThreadFlags.mockReturnValue(new Promise<ThreadRow>((resolve) => (answer = resolve)));
    const boxCalls = api.getBox.mock.calls.length;
    const star = useMailStore.getState().setFlags('t1', { flagged: true });
    expect(starred('t1')).toBe(true);
    expect(useMailStore.getState().detail?.thread.flagged).toBe(true);
    answer(row('t1', { flagged: true, unread: false }));
    await star;
    expect(starred('t1')).toBe(true);
    expect(useMailStore.getState().rows.find((r) => r.id === 't1')?.unread).toBe(false);
    expect(api.getBox).toHaveBeenCalledTimes(boxCalls);
    expect(toast.toastError).not.toHaveBeenCalled();
  });

  it('keeps the star through a list answer that was read before the provider took it', async () => {
    await useMailStore.getState().show(view);
    let answer: (r: ThreadRow) => void = () => undefined;
    api.setThreadFlags.mockReturnValue(new Promise<ThreadRow>((resolve) => (answer = resolve)));
    const star = useMailStore.getState().setFlags('b', { flagged: true });
    await useMailStore.getState().refresh(); // realtime: the index does not have the star yet
    expect(starred('b')).toBe(true);
    answer(row('b', { flagged: true }));
    await star;
    expect(starred('b')).toBe(true);
  });

  it('comes off again and says so when the provider refuses (502)', async () => {
    await useMailStore.getState().show(view);
    status.responseStatus.mockReturnValue(502);
    let refuse: (e: Error) => void = () => undefined;
    api.setThreadFlags.mockReturnValue(new Promise<ThreadRow>((_, reject) => (refuse = reject)));
    const star = useMailStore.getState().setFlags('b', { flagged: true });
    expect(starred('b')).toBe(true);
    refuse(new Error('502'));
    await star;
    expect(starred('b')).toBe(false);
    expect(toast.toastError).toHaveBeenCalledWith('Your mail provider did not take that change.');
  });
});

describe('memory', () => {
  const folder = (id: string): MailView => ({ kind: 'folder', folder: id });

  it('shows a view seen before at once when switching back, and reads it again behind it', async () => {
    await useMailStore.getState().show(view);
    api.getFolderThreads.mockResolvedValue(boxAnswer(['x']));
    await useMailStore.getState().show(folder('f1'));
    let answer: (a: { threads: ThreadRow[]; next: string }) => void = () => undefined;
    api.getBox.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const back = useMailStore.getState().show(view);
    expect(useMailStore.getState().loaded).toBe(true);
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    answer(boxAnswer(['n', 'a', 'b', 'c']));
    await back;
    expect(useMailStore.getState().rows.map((r) => r.id)).toEqual(['n', 'a', 'b', 'c']);
  });

  it('shows nothing old for a view never seen', async () => {
    await useMailStore.getState().show(view);
    api.getFolderThreads.mockReturnValue(new Promise(() => undefined));
    void useMailStore.getState().show(folder('f1'));
    expect(useMailStore.getState().loaded).toBe(false);
    expect(useMailStore.getState().rows).toEqual([]);
  });

  it(`keeps the last ${KEPT_VIEWS} views`, async () => {
    api.getFolderThreads.mockResolvedValue(boxAnswer(['x']));
    for (let i = 0; i <= KEPT_VIEWS; i += 1) await useMailStore.getState().show(folder(`f${i}`));
    api.getFolderThreads.mockReturnValue(new Promise(() => undefined));
    void useMailStore.getState().show(folder('f1'));
    expect(useMailStore.getState().loaded).toBe(true);
    void useMailStore.getState().show(folder('f0'));
    expect(useMailStore.getState().loaded).toBe(false);
  });

  it('opens a thread seen before at once, and reads it again behind it', async () => {
    api.getThread.mockResolvedValue(detail('offered'));
    await useMailStore.getState().open('t1');
    await useMailStore.getState().open(null);
    api.getThread.mockResolvedValue(detail('accepted'));
    const again = useMailStore.getState().open('t1');
    expect(useMailStore.getState().detail?.findings[0]?.state).toBe('offered');
    await again;
    expect(useMailStore.getState().detail?.findings[0]?.state).toBe('accepted');
  });

  it(`keeps the last ${KEPT_THREADS} threads`, async () => {
    api.getThread.mockImplementation(async (id: string) => ({ ...detail('offered'), thread: row(id) }));
    for (let i = 0; i <= KEPT_THREADS; i += 1) await useMailStore.getState().open(`t${i}`);
    await useMailStore.getState().open(null);
    api.getThread.mockReturnValue(new Promise(() => undefined));
    void useMailStore.getState().open('t1');
    expect(useMailStore.getState().detail?.thread.id).toBe('t1');
    void useMailStore.getState().open('t0');
    expect(useMailStore.getState().detail).toBeNull();
  });

  it('fetches a thread ahead once, and the open joins that request', async () => {
    api.getThread.mockResolvedValue(detail('offered'));
    useMailStore.getState().prefetch('t1');
    useMailStore.getState().prefetch('t1');
    await useMailStore.getState().open('t1');
    expect(api.getThread).toHaveBeenCalledTimes(1);
    expect(useMailStore.getState().detail?.thread.id).toBe('t1');
  });

  it('asks for the newest body, without reading it, when a thread is fetched ahead', async () => {
    api.getThread.mockResolvedValue({ ...detail('offered'), messages: [{ id: 'm1' }, { id: 'm2' }] });
    useMailStore.getState().prefetch('t1');
    await vi.waitFor(() => expect(api.getBody).toHaveBeenCalledWith('m2', { peek: true, theme: 'light' }));
    expect(api.getBody).toHaveBeenCalledTimes(1);
  });

  it('fetches the thread under the open one', async () => {
    api.getThread.mockImplementation(async (id: string) => ({ ...detail('offered'), thread: row(id) }));
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('a');
    expect(api.getThread).toHaveBeenCalledWith('b');
  });

  it('forgets everything when the person changes', async () => {
    await useMailStore.getState().show(view);
    forgetMail();
    api.getBox.mockReturnValue(new Promise(() => undefined));
    void useMailStore.getState().show(view);
    expect(useMailStore.getState().rows).toEqual([]);
  });
});

describe('findings', () => {
  it('replaces the finding from the answer and reads the thread again', async () => {
    api.getThread.mockResolvedValueOnce(detail('offered')).mockResolvedValue(detail('accepted'));
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('t1');
    expect(useMailStore.getState().detail?.findings[0]?.state).toBe('offered');
    api.acceptFinding.mockResolvedValue(detail('accepted').findings[0]);
    await useMailStore.getState().accept('f1');
    expect(api.acceptFinding).toHaveBeenCalledWith('f1');
    await useMailStore.getState().accept('f1', 'tentative');
    expect(api.acceptFinding).toHaveBeenLastCalledWith('f1', undefined, 'tentative');
    expect(useMailStore.getState().detail?.findings[0]?.state).toBe('accepted');
    expect(api.getThread).toHaveBeenCalledTimes(3);
    expect(useMailStore.getState().busy).toEqual([]);
  });

  it('copies for Drift and returns the text and the address', async () => {
    api.getThread.mockResolvedValue(detail('offered'));
    api.driftFinding.mockResolvedValue({ text: 'Sports day', url: 'https://drift.example.org' });
    await useMailStore.getState().open('t1');
    expect(await useMailStore.getState().copyForDrift('f1')).toEqual({ text: 'Sports day', url: 'https://drift.example.org' });
  });

  it('says so when a thread is not there', async () => {
    api.getThread.mockRejectedValue(new Error('404'));
    await useMailStore.getState().open('gone');
    expect(useMailStore.getState().detailFailed).toBe(true);
  });
});

describe('the rollup', () => {
  it('shows the new rollup when the thread is read again after a realtime message', async () => {
    const first = detail('offered');
    const second = detail('offered', 2);
    api.getThread.mockResolvedValueOnce(first).mockResolvedValue(second);
    await useMailStore.getState().show(view);
    await useMailStore.getState().open('t1');
    expect(useMailStore.getState().detail?.findings).toHaveLength(1);
    await useMailStore.getState().unarchive('t1');
    expect(useMailStore.getState().detail?.findings).toHaveLength(2);
  });
});
