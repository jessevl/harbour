/**
 * @file calendarStore.test.ts
 * @description The windows the views ask for: a day is one day, a week runs Monday to Monday (Sunday to Sunday when the household's weeks start then), a month shows six whole weeks (42 days, under the server's 62), and stepping moves by a day, a week or a month; also the People toggles of the store. Now ticks each minute and a view that showed today follows it over midnight (this week becomes the new week on Monday); a realtime refresh that answers after the person paged on is not shown on the new week.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { RangeAnswer } from '@/api/davTypes';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { windowKey } from '@/sync/dav/windows';
import { offlineDb } from '@/sync/offlineDb';
import { DEFAULT_TOGGLES } from '@/lib/calendarFilter';
import { syncEvents } from '@/sync/engine/events';
// No server in this file: a window comes from the device or not at all.
vi.mock('@/api/calendarApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/calendarApi')>()),
  getRange: async () => {
    throw new Error('offline');
  },
  getCollections: async () => [],
}));

import { answerFor, followToday, forgetSeenWindows, migrateSaved, stepAnchor, useCalendarStore, windowFor } from './calendarStore';

describe('windowFor', () => {
  it('asks for the day, the week from Monday, the lanes as a week, and six weeks for a month', () => {
    expect(windowFor('day', '2026-11-11', 'Europe/Amsterdam', 1)).toEqual({ from: '2026-11-11', to: '2026-11-12', tz: 'Europe/Amsterdam' });
    expect(windowFor('week', '2026-11-15', 'Europe/Amsterdam', 1)).toEqual({ from: '2026-11-09', to: '2026-11-16', tz: 'Europe/Amsterdam' });
    expect(windowFor('lanes', '2026-11-11', 'UTC', 1)).toMatchObject({ from: '2026-11-09', to: '2026-11-16' });
    expect(windowFor('month', '2026-11-20', 'UTC', 1)).toEqual({ from: '2026-10-26', to: '2026-12-07', tz: 'UTC' });
  });

  it('starts the week and the month on Sunday when the household does', () => {
    expect(windowFor('week', '2026-11-15', 'UTC', 0)).toMatchObject({ from: '2026-11-15', to: '2026-11-22' });
    expect(windowFor('lanes', '2026-11-14', 'UTC', 0)).toMatchObject({ from: '2026-11-08', to: '2026-11-15' });
    expect(windowFor('month', '2026-11-20', 'UTC', 0)).toMatchObject({ from: '2026-11-01', to: '2026-12-13' });
    // Saturday to Sunday turns the week over; Sunday to Monday no longer does.
    expect(followToday('week', '2026-11-12', 'UTC', 0, 28, '2026-11-14', '2026-11-15')).toBe('2026-11-15');
    expect(followToday('week', '2026-11-15', 'UTC', 0, 28, '2026-11-15', '2026-11-16')).toBeNull();
  });

  it('steps by the unit of the view', () => {
    expect(stepAnchor('day', '2026-11-11', 1)).toBe('2026-11-12');
    expect(stepAnchor('week', '2026-11-11', -1)).toBe('2026-11-04');
    expect(stepAnchor('month', '2026-11-11', 1)).toBe('2026-12-01');
  });
});

describe('the People toggles', () => {
  beforeEach(() => useCalendarStore.setState({ toggles: DEFAULT_TOGGLES }));

  it('switches a person off and on again, and Everyone and Work calendars on their own', () => {
    const store = useCalendarStore.getState();
    store.togglePerson('p1');
    expect(useCalendarStore.getState().toggles.hiddenPeople).toEqual(['p1']);
    store.togglePerson('p1');
    expect(useCalendarStore.getState().toggles.hiddenPeople).toEqual([]);
    store.toggleEveryone();
    store.toggleWork();
    store.toggleHolidays();
    expect(useCalendarStore.getState().toggles).toMatchObject({ everyone: false, work: false, holidays: false });
  });

  it('carries a saved Family toggle from before version 2 over to Everyone', () => {
    expect(migrateSaved({ view: 'lanes', toggles: { hiddenPeople: ['p1'], family: false, work: true } }, 1)).toEqual({ view: 'lanes', toggles: { hiddenPeople: ['p1'], everyone: false, work: true, holidays: true, handoffs: true, hiddenCalendars: [], band: true } });
    expect(migrateSaved(undefined, 1)).toEqual({ toggles: DEFAULT_TOGGLES });
  });

  it('starts the Public holidays toggle on for settings saved before version 5, and keeps a saved one', () => {
    expect(migrateSaved({ view: 'week', toggles: { hiddenPeople: [], everyone: true, work: false } }, 4).toggles.holidays).toBe(true);
    expect(migrateSaved({ toggles: { hiddenPeople: [], everyone: true, work: false, holidays: false } }, 5).toggles.holidays).toBe(false);
  });
});

describe('selecting a created event', () => {
  beforeEach(() => useCalendarStore.setState({ selectedKey: null }));

  it('maps a block drawn before the temporary id was swapped to the real id, so its panel opens', () => {
    const unsubscribe = useCalendarStore.getState().start('UTC', [], 1);
    syncEvents.emit({ type: 'id-replaced', from: 'temp-1', to: 'real-1' });
    useCalendarStore.getState().select('temp-1/2026-11-14T08:00:00+01:00');
    expect(useCalendarStore.getState().selectedKey).toBe('real-1');
    useCalendarStore.getState().select('other/2026-11-14T08:00:00+01:00');
    expect(useCalendarStore.getState().selectedKey).toBe('other/2026-11-14T08:00:00+01:00');
    unsubscribe?.();
  });
});

describe('the window on screen', () => {
  const week = (from: string, to: string, summary: string): RangeAnswer => ({ ...buildH3Range(H3_DEFAULT_PEOPLE), from, to, tz: 'UTC', instances: [{ ...buildH3Range(H3_DEFAULT_PEOPLE).instances[0] as NonNullable<RangeAnswer["instances"][number]>, summary }] });
  const spec = { from: '2026-11-09', to: '2026-11-16', tz: 'UTC' };

  it('shows nothing for a window it has not seen, never the previous week', () => {
    forgetSeenWindows();
    const shown = week('2026-11-02', '2026-11-09', 'last week');
    expect(answerFor(spec, shown)).toBeNull();
    expect(answerFor({ ...spec, from: '2026-11-02', to: '2026-11-09' }, shown)).toBe(shown);
  });

  it('empties the grid at once when the person steps to a week it has not seen, and fills it with that week only', async () => {
    forgetSeenWindows();
    await offlineDb.windows.clear();
    const old = week('2026-11-02', '2026-11-09', 'last week');
    useCalendarStore.setState({ view: 'week', anchor: '2026-11-04', tz: 'UTC', answer: old });
    useCalendarStore.getState().goTo('2026-11-11');
    expect(useCalendarStore.getState().answer).toBeNull();
    await offlineDb.windows.put({ key: windowKey(spec), version: 'v', fetchedAt: 1, payload: week(spec.from, spec.to, 'this week') });
    useCalendarStore.getState().goTo('2026-11-12');
    await vi.waitFor(() => expect(useCalendarStore.getState().answer?.instances[0]?.summary).toBe('this week'));
    // A week seen in this session is there in the same tick when the person comes back to it.
    useCalendarStore.getState().goTo('2026-11-20');
    expect(useCalendarStore.getState().answer).toBeNull();
    useCalendarStore.getState().goTo('2026-11-10');
    expect(useCalendarStore.getState().answer?.instances[0]?.summary).toBe('this week');
  });
});

describe('the day turning', () => {
  it('follows today in a view that showed it, and leaves a view that showed another period', () => {
    // Sunday to Monday: this week becomes the new week.
    expect(followToday('week', '2026-11-12', 'UTC', 1, 28, '2026-11-15', '2026-11-16')).toBe('2026-11-16');
    expect(followToday('lanes', '2026-11-15', 'UTC', 1, 28, '2026-11-15', '2026-11-16')).toBe('2026-11-16');
    // Midweek the week still holds the new day; another week is left alone.
    expect(followToday('week', '2026-11-12', 'UTC', 1, 28, '2026-11-12', '2026-11-13')).toBeNull();
    expect(followToday('week', '2026-11-19', 'UTC', 1, 28, '2026-11-15', '2026-11-16')).toBeNull();
    expect(followToday('day', '2026-11-12', 'UTC', 1, 28, '2026-11-12', '2026-11-13')).toBe('2026-11-13');
    expect(followToday('day', '2026-11-20', 'UTC', 1, 28, '2026-11-12', '2026-11-13')).toBeNull();
    expect(followToday('month', '2026-11-01', 'UTC', 1, 28, '2026-11-30', '2026-12-01')).toBe('2026-12-01');
    expect(followToday('month', '2026-11-01', 'UTC', 1, 28, '2026-11-12', '2026-11-13')).toBeNull();
    expect(followToday('agenda', '2026-11-12', 'UTC', 1, 28, '2026-11-12', '2026-11-13')).toBe('2026-11-13');
  });

  it('ticks each minute while open and moves this week on at midnight on Sunday', () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      vi.setSystemTime(new Date('2026-11-15T23:58:30Z'));
      useCalendarStore.setState({ view: 'week', anchor: '2026-11-12' });
      const stop = useCalendarStore.getState().start('UTC', [], 1);
      expect(useCalendarStore.getState().now).toEqual({ date: '2026-11-15', minutes: 23 * 60 + 58 });
      vi.advanceTimersByTime(60_000);
      expect(useCalendarStore.getState().now.minutes).toBe(23 * 60 + 59);
      expect(useCalendarStore.getState().anchor).toBe('2026-11-12');
      vi.advanceTimersByTime(60_000);
      expect(useCalendarStore.getState().now.date).toBe('2026-11-16');
      expect(useCalendarStore.getState().anchor).toBe('2026-11-16');
      stop();
      // Closed, it ticks no more.
      vi.advanceTimersByTime(5 * 60_000);
      expect(useCalendarStore.getState().now.minutes).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('a realtime refresh', () => {
  it('is not shown on the week the person paged on to, and is kept for its own week', async () => {
    forgetSeenWindows();
    await offlineDb.windows.clear();
    const spec = { from: '2026-11-09', to: '2026-11-16', tz: 'UTC' };
    const answer = (summary: string): RangeAnswer => ({ ...buildH3Range(H3_DEFAULT_PEOPLE), ...spec, instances: [{ ...(buildH3Range(H3_DEFAULT_PEOPLE).instances[0] as RangeAnswer['instances'][number]), summary }] });
    useCalendarStore.setState({ view: 'week', anchor: '2026-11-11' });
    const stop = useCalendarStore.getState().start('UTC', [], 1);
    await offlineDb.windows.put({ key: windowKey(spec), version: 'v2', fetchedAt: 2, payload: answer('refreshed') });
    syncEvents.emit({ type: 'windows-changed' });
    useCalendarStore.getState().goTo('2026-11-18');
    await vi.waitFor(() => expect(answerFor(spec, null)?.instances[0]?.summary).toBe('refreshed'));
    expect(useCalendarStore.getState().answer?.instances[0]?.summary).not.toBe('refreshed');
    expect(useCalendarStore.getState().anchor).toBe('2026-11-18');
    stop();
  });
});

describe('the Show care handoffs switch', () => {
  it('starts on, for settings saved before it, and keeps a saved off', () => {
    expect(migrateSaved({ toggles: { hiddenPeople: [], everyone: true, work: false, holidays: true } }, 5).toggles.handoffs).toBe(true);
    expect(migrateSaved({ toggles: { hiddenPeople: [], everyone: true, work: false, holidays: true, handoffs: false } }, 5).toggles.handoffs).toBe(false);
  });
});
