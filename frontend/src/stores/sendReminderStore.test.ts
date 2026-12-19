/**
 * @file sendReminderStore.test.ts
 * @description The reminder chosen with Send: days count from now or from a scheduled send, a picked time is kept as it is, it is asked for once against the outbox row after the send, and a failure is said without undoing the send.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { chooseReminder, remindAfterSend, reminderTime, restoreReminder, useSendReminder } from './sendReminderStore';

const api = vi.hoisted(() => ({ setReminder: vi.fn() }));
const compose = vi.hoisted(() => ({ setDraftRemind: vi.fn() }));
vi.mock('@/api/composeApi', () => compose);
const toasts = vi.hoisted(() => ({ toastError: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@frameer/components', () => toasts);

const TZ = 'Europe/Amsterdam';

beforeEach(() => {
  vi.clearAllMocks();
  api.setReminder.mockResolvedValue(undefined);
  compose.setDraftRemind.mockResolvedValue(undefined);
  useSendReminder.setState({ pending: null });
});

describe('reminderTime', () => {
  const now = new Date('2026-11-16T10:00:00Z');
  it('counts days from now, or from a scheduled send', () => {
    expect(reminderTime({ kind: 'in', id: '3d', label: '3 days' }, TZ, undefined, now).at).toBe('2026-11-19T07:30:00+01:00');
    expect(reminderTime({ kind: 'in', id: '1d', label: '1 day' }, TZ, '2026-11-20T07:30:00+01:00', now).at).toBe('2026-11-21T07:30:00+01:00');
  });
  it('keeps a picked time', () => {
    expect(reminderTime({ kind: 'at', at: '2026-12-01T09:00:00+01:00', words: 'Tuesday 09:00' }, TZ, undefined, now)).toEqual({ at: '2026-12-01T09:00:00+01:00', words: 'Tuesday 09:00' });
  });
});

describe('remindAfterSend', () => {
  it('does nothing without a choice', async () => {
    await remindAfterSend('o1');
    expect(api.setReminder).not.toHaveBeenCalled();
  });
  it('asks once against the outbox row and clears the choice', async () => {
    useSendReminder.getState().set({ kind: 'at', at: '2026-12-01T09:00:00+01:00', words: 'x' });
    await remindAfterSend('o1');
    expect(api.setReminder).toHaveBeenCalledWith({ outbox: 'o1' }, '2026-12-01T09:00:00+01:00');
    expect(useSendReminder.getState().pending).toBeNull();
    await remindAfterSend('o2');
    expect(api.setReminder).toHaveBeenCalledTimes(1);
  });
  it('says so when the reminder fails', async () => {
    api.setReminder.mockRejectedValue(new Error('no'));
    useSendReminder.getState().set({ kind: 'in', id: '1d', label: '1 day' });
    await remindAfterSend('o1');
    expect(toasts.toastError).toHaveBeenCalled();
  });
});

describe('the reminder kept with the draft', () => {
  it('is saved with the draft when chosen and cleared, and comes back when the draft opens', () => {
    chooseReminder({ kind: 'in', id: '3d', label: '3 days' }, 'd1');
    expect(compose.setDraftRemind).toHaveBeenCalledWith('d1', { kind: 'in', id: '3d', label: '3 days' });
    chooseReminder(null, 'd1');
    expect(compose.setDraftRemind).toHaveBeenLastCalledWith('d1', null);
    restoreReminder({ kind: 'in', id: '1w', label: '1 week' });
    expect(useSendReminder.getState().pending).toEqual({ kind: 'in', id: '1w', label: '1 week' });
    restoreReminder(undefined);
    expect(useSendReminder.getState().pending).toBeNull();
  });
});
