/**
 * @file useReminders.test.tsx
 * @description The calendar's reminder toasts: they come from the weeks of today and the next two days whatever the window on screen (one week, or two across a Monday), an all-day event's reads "today" or "tomorrow" and a timed one its time, never "at 00:00", a cancelled one never comes, and the toast shows when the alarm is due.
 */
import { renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Instance, RangeAnswer } from '@/api/davTypes';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { dueReminders, reminderText, reminderWindows, useReminders } from './useReminders';

const toast = vi.hoisted(() => vi.fn());
vi.mock('@frameer/components', async (importOriginal) => ({ ...(await importOriginal<typeof import('@frameer/components')>()), toastInfo: toast }));
const win = vi.hoisted(() => ({ loadWindow: vi.fn(), readWindow: vi.fn(async () => undefined), watchWindow: vi.fn(() => () => undefined) }));
vi.mock('@/sync/dav/windows', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/sync/dav/windows')>()), ...win }));

const base = buildH3Range(H3_DEFAULT_PEOPLE);
const event = (over: Partial<Instance>): Instance => ({ ...(base.instances[0] as Instance), key: 'e', status: 'confirmed', ...over });
const tz = 'Europe/Amsterdam';

afterEach(() => {
  vi.useRealTimers();
  toast.mockClear();
});

describe('the reminders’ windows', () => {
  it('are the week of today, and the next week too when the next two days cross the first day of a week (Monday, or Sunday)', () => {
    expect(reminderWindows('2026-11-11', tz, 1).map((w) => w.from)).toEqual(['2026-11-09']);
    expect(reminderWindows('2026-11-14', tz, 1).map((w) => w.from)).toEqual(['2026-11-09', '2026-11-16']);
    // From Sunday, the 14th to the 16th cross into the week of Sunday the 15th.
    expect(reminderWindows('2026-11-14', tz, 0).map((w) => w.from)).toEqual(['2026-11-08', '2026-11-15']);
    expect(reminderWindows('2026-11-11', tz, 0).map((w) => w.from)).toEqual(['2026-11-08']);
  });
});

describe('the words of a reminder', () => {
  it('says an all-day event is today or tomorrow, not at 00:00', () => {
    expect(reminderText({ summary: 'Bins out', start: '2026-11-12T00:00:00+01:00', allDay: true }, '2026-11-11T08:00:00Z', tz)).toBe('Bins out tomorrow');
    expect(reminderText({ summary: 'Bins out', start: '2026-11-12T00:00:00+01:00', allDay: true }, '2026-11-12T06:00:00Z', tz)).toBe('Bins out today');
  });

  it('says the time of a timed event, and the day when it is not today', () => {
    expect(reminderText({ summary: 'Football', start: '2026-11-11T16:45:00+01:00', allDay: false }, '2026-11-11T15:30:00Z', tz)).toBe('Football at 16:45');
    expect(reminderText({ summary: 'Flight', start: '2026-11-12T07:00:00+01:00', allDay: false }, '2026-11-11T19:00:00Z', tz)).toBe('Flight tomorrow at 07:00');
    expect(reminderText({ summary: 'Camp', start: '2026-11-14T00:00:00+01:00', allDay: true }, '2026-11-11T19:00:00Z', tz)).toBe('Camp on Sat 14 Nov');
  });

  it('leaves out reminders past, more than a day off, and of a cancelled event', () => {
    const now = Date.parse('2026-11-11T12:00:00Z');
    const reminders = ['2026-11-11T11:00:00Z', '2026-11-11T13:00:00Z', '2026-11-13T13:00:00Z'];
    expect(dueReminders([event({ reminders })], now, tz).map((r) => r.at)).toEqual([Date.parse('2026-11-11T13:00:00Z')]);
    expect(dueReminders([event({ reminders, status: 'cancelled' })], now, tz)).toEqual([]);
  });
});

describe('useReminders', () => {
  it('toasts the coming day’s reminder from its own windows, whatever the calendar shows', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    vi.setSystemTime(new Date('2026-11-11T15:00:00Z'));
    const answer: RangeAnswer = { ...base, instances: [event({ summary: 'Football', start: '2026-11-11T16:45:00+01:00', reminders: ['2026-11-11T15:30:00Z'] })] };
    win.loadWindow.mockResolvedValue({ answer, source: 'network' });
    renderHook(() => useReminders(tz, '2026-11-11'));
    expect(win.loadWindow).toHaveBeenCalledWith(expect.objectContaining({ from: '2026-11-09', to: '2026-11-16' }));
    await vi.waitFor(() => expect(vi.getTimerCount()).toBeGreaterThan(0));
    vi.advanceTimersByTime(30 * 60_000);
    expect(toast).toHaveBeenCalledWith('Football at 16:45');
  });
});
