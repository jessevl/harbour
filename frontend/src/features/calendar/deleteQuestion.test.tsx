/**
 * @file deleteQuestion.test.tsx
 * @description Deleting from the menu and the swipe: without guests the delete is queued at once with a toast that names what went and an Undo that queues the restore; a repeating event's one occurrence or tail says so; no held dates means no Undo; an event with guests deleted whole asks first, and Undo after telling says they were told.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToastStore } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { queueDelete, queueRestore } from '@/sync/dav/operations';
import { askDelete, backWords, deletedWords } from './deleteQuestion';

vi.mock('@/sync/dav/operations', () => ({ queueDelete: vi.fn(async () => ({ scope: 'series' })), queueRestore: vi.fn(async () => undefined) }));

const football = { object: 'o1', summary: 'Football', recurrenceId: '2026-11-18T16:45:00+01:00' };
const lastToast = () => useToastStore.getState().toasts.at(-1);

beforeEach(() => {
  vi.mocked(queueDelete).mockClear();
  vi.mocked(queueRestore).mockClear();
  useToastStore.setState({ toasts: [] });
  useConfirmStore.getState().cancel();
});

describe('the words', () => {
  it('name what went and what the guests were told', () => {
    expect(deletedWords('Football', 'series')).toBe('Deleted Football');
    expect(deletedWords('Football', 'occurrence')).toBe('Deleted Football, this one only');
    expect(deletedWords('Football', 'following')).toBe('Deleted Football from this one on');
    expect(backWords('Football', 3)).toBe('Football is back. The 3 guests were told it was cancelled; invite them again from the event if it goes ahead.');
  });
});

describe('askDelete', () => {
  it('deletes at once with Undo', async () => {
    const onDeleted = vi.fn();
    askDelete(football, 'series', 0, onDeleted);
    expect(useConfirmStore.getState().isOpen).toBe(false);
    expect(queueDelete).toHaveBeenCalledWith('o1', { scope: 'series' });
    expect(onDeleted).toHaveBeenCalled();
    await vi.waitFor(() => expect(lastToast()?.message).toBe('Deleted Football'));
    lastToast()?.onUndo?.();
    expect(queueRestore).toHaveBeenCalledWith('o1', { scope: 'series' });
  });

  it('deletes one occurrence with its recurrence id, and its Undo carries the dates', async () => {
    const undo = { scope: 'occurrence' as const, dates: { exdates: [] } };
    vi.mocked(queueDelete).mockResolvedValueOnce(undo);
    askDelete(football, 'occurrence', 2);
    expect(useConfirmStore.getState().isOpen).toBe(false); // the guests are not told of one occurrence
    expect(queueDelete).toHaveBeenCalledWith('o1', { scope: 'occurrence', recurrenceId: football.recurrenceId });
    await vi.waitFor(() => expect(lastToast()?.message).toBe('Deleted Football, this one only'));
    lastToast()?.onUndo?.();
    expect(queueRestore).toHaveBeenCalledWith('o1', undo);
    expect(lastToast()?.message).toBe('Deleted Football, this one only');
  });

  it('offers no Undo when the dates were not held', async () => {
    vi.mocked(queueDelete).mockResolvedValueOnce(undefined);
    askDelete(football, 'following', 0);
    await vi.waitFor(() => expect(lastToast()?.message).toBe('Deleted Football from this one on'));
    expect(lastToast()?.onUndo).toBeUndefined();
  });

  it('asks about guests first; Undo after telling says they were told', async () => {
    askDelete(football, 'series', 3);
    expect(queueDelete).not.toHaveBeenCalled();
    const ask = useConfirmStore.getState();
    expect(ask).toMatchObject({ isOpen: true, title: 'Delete Football?', message: 'Tell the 3 people it is cancelled?', confirmLabel: 'Tell them and delete' });
    ask.confirm();
    expect(queueDelete).toHaveBeenCalledWith('o1', { scope: 'series' });
    await vi.waitFor(() => expect(lastToast()?.message).toBe('Deleted Football'));
    lastToast()?.onUndo?.();
    expect(lastToast()?.message).toBe(backWords('Football', 3));
  });
});
