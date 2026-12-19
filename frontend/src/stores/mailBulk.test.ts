/**
 * @file mailBulk.test.ts
 * @description One change to the selected threads: archive takes the rows out at once and sends one request and tells the page which left, its toast has one Undo that sends unarchive, Spam's and Trash's Undo put each thread back where it came from, a refusal puts the failed rows back where they were and selects them again, a partial failure says how many, flags leave the rows in place, and a drag of one of several selected threads carries them all.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { applyBulk, BULK_WORDS, bulkMove, draggedSelection } from './mailBulk';
import { useMailSelectionStore } from './mailSelectionStore';
import { useMailAccountsStore } from './mailAccountsStore';
import { onThreadsLeave, type Leaving } from './mailLeave';
import { useMailStore } from './mailStore';

const api = vi.hoisted(() => ({ bulkThreads: vi.fn() }));
const toast = vi.hoisted(() => ({ toastSuccess: vi.fn(), toastError: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@frameer/components', () => toast);

const row = (id: string): ThreadRow => ({ id, subject: id, inbox: true, flagged: false, unread: true }) as ThreadRow;
const ids = (): string[] => useMailStore.getState().rows.map((r) => r.id);
const refresh = vi.fn(() => Promise.resolve());

beforeEach(() => {
  vi.clearAllMocks();
  useMailStore.setState({ rows: ['a', 'b', 'c', 'd'].map(row), refresh, view: null });
  useMailSelectionStore.setState({ ids: ['a', 'c'], anchor: 'c', selecting: false });
});

describe('applyBulk', () => {
  it('takes the rows out at once, sends one request and offers one Undo for Archive', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    const work = applyBulk(['a', 'c'], { action: 'archive' }, { success: BULK_WORDS.archive, verb: 'archived' });
    expect(ids()).toEqual(['b', 'd']);
    expect(api.bulkThreads).toHaveBeenCalledTimes(1);
    expect(api.bulkThreads).toHaveBeenCalledWith(['a', 'c'], { action: 'archive' });
    await work;
  });

  it('says what was done and its Undo puts the threads back in the Inbox', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    await applyBulk(['a', 'c'], { action: 'archive' }, { success: BULK_WORDS.archive, verb: 'archived' });
    expect(toast.toastSuccess).toHaveBeenCalledTimes(1);
    const [words, undo] = toast.toastSuccess.mock.calls[0] ?? [];
    expect(words).toBe('Archived 2 conversations');
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    (undo as () => void)();
    await vi.waitFor(() => expect(api.bulkThreads).toHaveBeenLastCalledWith(['a', 'c'], { action: 'unarchive' }));
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
  });

  it('puts back what the server could not do, selects it again and says how many', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a'], failed: [{ id: 'c', error: 'That did not work.' }] });
    await applyBulk(['a', 'c'], { action: 'trash' }, { success: BULK_WORDS.move('Trash'), verb: 'moved to Trash' });
    expect(ids()).toEqual(['b', 'c', 'd']);
    expect(useMailSelectionStore.getState().ids).toEqual(['c']);
    expect(toast.toastError).toHaveBeenCalledWith('1 of 2 could not be moved to Trash. They are still selected.');
    expect(toast.toastSuccess).not.toHaveBeenCalled();
  });

  it('puts everything back when the request itself fails', async () => {
    api.bulkThreads.mockRejectedValueOnce(new Error('offline'));
    await applyBulk(['a', 'c'], { action: 'archive' }, { success: BULK_WORDS.archive, verb: 'archived' });
    expect(ids()).toEqual(['a', 'b', 'c', 'd']);
    expect(useMailSelectionStore.getState().ids).toEqual(['a', 'c']);
    expect(toast.toastError).toHaveBeenCalledWith('That could not be archived.');
  });

  it('leaves the rows in place for the star and read, and says nothing', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    await applyBulk(['a', 'c'], { action: 'flags', flagged: true }, { verb: 'changed' });
    expect(ids()).toEqual(['a', 'b', 'c', 'd']);
    expect(toast.toastSuccess).not.toHaveBeenCalled();
    expect(useMailSelectionStore.getState().ids).toEqual(['a', 'c']);
  });

  it('ends the selection after a move, but keeps what failed', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    await applyBulk(['a', 'c'], { action: 'archive' }, { verb: 'archived' });
    expect(useMailSelectionStore.getState().ids).toEqual([]);
  });

  it('does nothing for no threads', async () => {
    await applyBulk([], { action: 'archive' }, { verb: 'archived' });
    expect(api.bulkThreads).not.toHaveBeenCalled();
  });
});

describe('threads that leave, and Undo of Spam and Trash', () => {
  it('tells the page which threads left and the list as it was; flags tell nothing', async () => {
    const left: Leaving[] = [];
    const stop = onThreadsLeave((l) => left.push(l));
    api.bulkThreads.mockResolvedValue({ done: ['a', 'c'], failed: [] });
    await applyBulk(['a', 'c'], { action: 'archive' }, { verb: 'archived' });
    await applyBulk(['b'], { action: 'flags', seen: true }, { verb: 'changed' });
    stop();
    expect(left).toHaveLength(1);
    expect(left[0]?.ids).toEqual(['a', 'c']);
    expect(left[0]?.before.map((r) => r.id)).toEqual(['a', 'b', 'c', 'd']);
  });

  it('puts trashed threads back where each came from, one change per place', async () => {
    useMailAccountsStore.setState({ folders: { j: [{ id: 'ja', account: 'j', path: 'Archive', name: 'Archive', role: 'archive', indexed: true, count: 0, parent: '' }] } });
    useMailStore.setState({ view: { kind: 'box', box: 'archive', chip: 'inbox' }, rows: [{ ...row('a'), inbox: false, account: 'j' }, { ...row('b'), inbox: false, account: 'x' }, { ...row('c'), inbox: false, account: 'j' }] });
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'b', 'c'], failed: [] });
    await applyBulk(['a', 'b', 'c'], { action: 'trash' }, { success: BULK_WORDS.move('Trash'), verb: 'moved to Trash' });
    const [words, undo] = toast.toastSuccess.mock.calls[0] ?? [];
    expect(words).toBe('Moved 3 conversations to Trash');
    api.bulkThreads.mockResolvedValue({ done: [], failed: [] });
    (undo as () => void)();
    await vi.waitFor(() => expect(api.bulkThreads).toHaveBeenCalledWith(['a', 'c'], { action: 'move', folder: 'ja' }));
    expect(api.bulkThreads).toHaveBeenCalledWith(['b'], { action: 'move', to: 'inbox' });
  });

  it('puts threads moved to Spam from the Inbox back in the Inbox', async () => {
    api.bulkThreads.mockResolvedValueOnce({ done: ['a', 'c'], failed: [] });
    await applyBulk(['a', 'c'], { action: 'spam' }, { success: BULK_WORDS.move('Spam'), verb: 'moved to Spam' });
    const [, undo] = toast.toastSuccess.mock.calls[0] ?? [];
    api.bulkThreads.mockResolvedValue({ done: ['a', 'c'], failed: [] });
    (undo as () => void)();
    await vi.waitFor(() => expect(api.bulkThreads).toHaveBeenLastCalledWith(['a', 'c'], { action: 'move', to: 'inbox' }));
  });
});

describe('dragging', () => {
  it('carries the selection when the dragged thread is one of several selected', () => {
    expect(draggedSelection('a')).toEqual(['a', 'c']);
    expect(draggedSelection('b')).toBeNull();
    useMailSelectionStore.setState({ ids: ['a'], anchor: 'a' });
    expect(draggedSelection('a')).toBeNull();
  });

  it('turns a single thread move into the bulk change', () => {
    expect(bulkMove({ folder: 'f1', name: 'Receipts' })).toEqual({ change: { action: 'move', folder: 'f1' }, where: 'Receipts' });
    expect(bulkMove({ to: 'inbox' })).toEqual({ change: { action: 'move', to: 'inbox' }, where: 'the Inbox' });
    expect(bulkMove({ to: 'spam' })).toEqual({ change: { action: 'spam' }, where: 'Spam' });
  });
});
