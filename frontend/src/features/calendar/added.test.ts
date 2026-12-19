/**
 * @file added.test.ts
 * @description The toast after adding an event says what, which day and what time, and carries Undo (and Show for a day off screen).
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToastStore } from '@frameer/components';
import { addedDay, addedWords, announceAdded } from './added';

const queueDelete = vi.fn();
vi.mock('@/sync/dav/operations', () => ({ queueDelete: (...args: unknown[]) => queueDelete(...args) }));

beforeEach(() => {
  useToastStore.setState({ toasts: [] });
  queueDelete.mockClear();
});

describe('addedWords', () => {
  it('names the title, the day and the time', () => {
    expect(addedWords({ summary: 'Dentist', start: { dateTime: '2026-12-02T15:30:00', tzid: 'Europe/Amsterdam' } })).toBe('Dentist · Wed 2 Dec 15:30');
    expect(addedWords({ summary: 'Standup', start: { dateTime: '2026-11-13T09:00:00', tzid: 'America/New_York' } }, 'Europe/Amsterdam')).toBe('Standup · Fri 13 Nov 09:00 New York · 15:00 here');
    expect(addedWords({ summary: 'Holiday', start: { date: '2026-12-02' } })).toBe('Holiday · Wed 2 Dec');
  });
});

describe('announceAdded', () => {
  it('offers Undo that removes the new event, and Show when asked', () => {
    const show = vi.fn();
    announceAdded({ summary: 'Dentist', start: { dateTime: '2026-12-02T15:30:00', tzid: 'Europe/Amsterdam' } }, 'tmp1', show);
    const toast = useToastStore.getState().toasts[0];
    expect(toast?.message).toBe('Added Dentist · Wed 2 Dec 15:30');
    toast?.onUndo?.();
    expect(queueDelete).toHaveBeenCalledWith('tmp1', expect.objectContaining({ scope: 'series' }));
    toast?.action?.onClick();
    expect(show).toHaveBeenCalled();
  });
});

describe('addedDay', () => {
  it('is the day the event lands on, on the household clock', () => {
    expect(addedDay({ summary: 'A', start: { dateTime: '2026-12-02T15:30:00', tzid: 'Europe/Amsterdam' } }, 'Europe/Amsterdam')).toBe('2026-12-02');
    expect(addedDay({ summary: 'A', start: { date: '2026-12-02' } }, 'Europe/Amsterdam')).toBe('2026-12-02');
    expect(addedDay({ summary: 'A', start: { dateTime: '2026-12-02T20:00:00', tzid: 'America/Los_Angeles' } }, 'Europe/Amsterdam')).toBe('2026-12-03');
  });

  it('reads a zone no browser knows on the household clock instead of throwing', () => {
    const event = { summary: 'Budget review', start: { dateTime: '2026-12-16T14:00:00', tzid: 'Customized Time Zone' } };
    expect(addedDay(event, 'Europe/Amsterdam')).toBe('2026-12-16');
    expect(addedWords(event, 'Europe/Amsterdam')).toMatch(/^Budget review · .* 14:00$/);
  });
});
