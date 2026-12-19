/**
 * @file mailRemindersStore.test.ts
 * @description The reminders store: it loads the list, sets a reminder on a thread (and reloads), takes one back at once and puts it back when the server refuses, and does nothing offline.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Reminder } from '@/api/mailTypes';
import { reminderOf, useMailReminders } from './mailRemindersStore';

const api = vi.hoisted(() => ({ listReminders: vi.fn(), setReminder: vi.fn() }));
const offline = vi.hoisted(() => ({ needsConnection: vi.fn(() => false) }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/stores/mailOffline', () => ({ MAIL_NEEDS_CONNECTION: 'Needs a connection', needsConnection: offline.needsConnection }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn(), toastSuccess: vi.fn() }));

const one = { id: 'r1', due: '2026-11-20T07:30:00+01:00', thread: { id: 't1' } } as Reminder;

beforeEach(() => {
  vi.clearAllMocks();
  offline.needsConnection.mockReturnValue(false);
  useMailReminders.setState({ reminders: [], loaded: false, failed: false });
  api.listReminders.mockResolvedValue([one]);
  api.setReminder.mockResolvedValue(undefined);
});

describe('mailRemindersStore', () => {
  it('loads, and finds the reminder of a thread', async () => {
    await useMailReminders.getState().load();
    expect(reminderOf(useMailReminders.getState().reminders, 't1')?.id).toBe('r1');
    expect(reminderOf(useMailReminders.getState().reminders, 'other')).toBeUndefined();
  });
  it('sets a reminder and reloads', async () => {
    expect(await useMailReminders.getState().remind('t1', one.due, 'Friday 07:30')).toBe(true);
    expect(api.setReminder).toHaveBeenCalledWith({ thread: 't1' }, one.due);
    expect(useMailReminders.getState().reminders).toHaveLength(1);
  });
  it('cancels at once and puts it back when the server refuses', async () => {
    useMailReminders.setState({ reminders: [one] });
    api.setReminder.mockRejectedValueOnce(new Error('no'));
    await useMailReminders.getState().cancel('t1');
    expect(api.setReminder).toHaveBeenCalledWith({ thread: 't1' }, null);
    expect(useMailReminders.getState().reminders).toHaveLength(1);
    api.listReminders.mockResolvedValue([]);
    await useMailReminders.getState().cancel('t1');
    expect(useMailReminders.getState().reminders).toEqual([]);
  });
  it('does nothing offline', async () => {
    offline.needsConnection.mockReturnValue(true);
    expect(await useMailReminders.getState().remind('t1', one.due, 'x')).toBe(false);
    expect(api.setReminder).not.toHaveBeenCalled();
  });
});
