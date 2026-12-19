/**
 * @file calendarDates.test.ts
 * @description The calendar's date arithmetic and filters on plain date strings: weeks start on Monday or, when the household says so, on Sunday, the month grid holds six rows, the range title reads like the breadcrumb ("9 to 15 November"), the clock and day come straight from an instant, durations read "1 h 30", a day next to today reads "tomorrow" or "on Tuesday 17 November", and the People toggles let instances through by lanes (calendarFilter.test.ts has the rest).
 */
import { describe, expect, it, vi } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import { addDays, addMonths, clock, clockOf, dayOf, daysBetween, dayWords, durationLabel, minutesOf, nowIn, nowInstant, monthGrid, monthStart, periodTitle, periodTitles, monthTitles, phonePeriodTitle, rangeTitle, wallAt, weekStart } from './calendarDates';
import { byDay, DEFAULT_TOGGLES, visibleInstances } from './calendarFilter';
import { firstDayOf } from './firstDay';

describe('calendar dates', () => {
  it('says a day next to today in words for a sentence', () => {
    expect(dayWords('2026-11-13', '2026-11-13')).toBe('today');
    expect(dayWords('2026-11-14', '2026-11-13')).toBe('tomorrow');
    expect(dayWords('2026-11-12', '2026-11-13')).toBe('yesterday');
    expect(dayWords('2026-11-17', '2026-11-13')).toBe('on Tuesday 17 November');
  });

  it('starts weeks on Monday, so Sunday 15 November belongs to the week of the 9th', () => {
    expect(weekStart('2026-11-15')).toBe('2026-11-09');
    expect(weekStart('2026-11-09')).toBe('2026-11-09');
    expect(weekStart('2026-11-16')).toBe('2026-11-16');
  });

  it('starts weeks on Sunday when the household does, so Sunday 15 November starts its own', () => {
    expect(weekStart('2026-11-15', 0)).toBe('2026-11-15');
    expect(weekStart('2026-11-14', 0)).toBe('2026-11-08');
    expect(weekStart('2026-11-09', 0)).toBe('2026-11-08');
    expect(weekStart('2027-01-01', 0)).toBe('2026-12-27');
    expect([firstDayOf('sunday'), firstDayOf('monday'), firstDayOf(undefined)]).toEqual([0, 1, 1]);
  });

  it('knows the days between', () => {
    expect(daysBetween('2026-11-09', '2026-11-16')).toBe(7);
    expect(addDays('2026-11-30', 1)).toBe('2026-12-01');
  });

  it('titles a range as the breadcrumb does', () => {
    expect(rangeTitle('2026-11-09', '2026-11-16')).toBe('9 to 15 November');
    expect(rangeTitle('2026-10-26', '2026-11-02')).toBe('26 October to 1 November');
    expect(rangeTitle('2026-11-10', '2026-11-11')).toBe('10 November');
  });

  it('titles the calendar\'s period with its year, both years across New Year', () => {
    expect(periodTitle('2026-11-09', '2026-11-16')).toBe('9 to 15 November 2026');
    expect(periodTitle('2026-10-26', '2026-11-02')).toBe('26 October to 1 November 2026');
    expect(periodTitle('2026-12-28', '2027-01-04')).toBe('28 December 2026 to 3 January 2027');
    expect(periodTitle('2026-11-10', '2026-11-11')).toBe('10 November 2026');
  });

  it('writes a wall time that runs past midnight on the next day, never as 24:00', () => {
    expect(wallAt('2026-11-11', 16 * 60 + 45)).toBe('2026-11-11T16:45:00');
    expect(wallAt('2026-11-11', 1440)).toBe('2026-11-12T00:00:00');
    expect(wallAt('2026-11-30', 1440 + 90)).toBe('2026-12-01T01:30:00');
    expect(clockOf(1440)).toBe('00:00');
  });

  it('lays a month out in six weeks, Monday first: November 2026 starts on a Sunday', () => {
    const grid = monthGrid('2026-11-20');
    expect(grid).toHaveLength(6);
    expect(grid[0]?.[0]).toBe('2026-10-26');
    expect(grid[0]?.[6]).toBe('2026-11-01');
    expect(monthStart('2026-11-20')).toBe('2026-11-01');
    expect(addMonths('2026-11-20', 1)).toBe('2026-12-01');
  });

  it('lays a month out from Sunday when the household does: November 2026 then starts on its first row', () => {
    const grid = monthGrid('2026-11-20', 0);
    expect(grid[0]?.[0]).toBe('2026-11-01');
    expect(grid[5]?.[6]).toBe('2026-12-12');
  });

  it('reads the day and clock of an instant in its own zone', () => {
    expect(dayOf('2026-11-11T16:45:00+01:00')).toBe('2026-11-11');
    expect(clock('2026-11-11T16:45:00+01:00')).toBe('16:45');
    expect(minutesOf('2026-11-11T16:45:00+01:00')).toBe(16 * 60 + 45);
    expect([durationLabel(90), durationLabel(45), durationLabel(120)]).toEqual(['1 h 30', '45 min', '2 h']);
  });
});

describe('the People toggles', () => {
  const answer = buildH3Range(H3_DEFAULT_PEOPLE);
  const collections = h3Collections(H3_DEFAULT_PEOPLE);

  it('lets everything through by default', () => {
    expect(visibleInstances(answer.instances, collections, DEFAULT_TOGGLES)).toHaveLength(23);
  });

  it('hides an instance only when all its lanes are off', () => {
    const shown = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, hiddenPeople: [H3_DEFAULT_PEOPLE.tim] });
    expect(shown.some((i) => i.summary === 'Football')).toBe(false);
    expect(shown.some((i) => i.summary === 'Dentist')).toBe(true);
  });

  it('groups by day, with an all-day instance on each of its days', () => {
    const days = ['2026-11-09', '2026-11-10', '2026-11-11'];
    const base = answer.instances.find((i) => i.allDay);
    if (!base) throw new Error('no all-day instance');
    const grouped = byDay([{ ...base, start: '2026-11-09T00:00:00+01:00', end: '2026-11-11T00:00:00+01:00' }], days);
    expect([...grouped.values()].map((list) => list.length)).toEqual([1, 1, 0]);
  });

  it('reads now in a fallback zone while the household has none, instead of throwing "Invalid time zone"', () => {
    for (const tz of ['', 'Not/AZone']) {
      expect(nowIn(tz).date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
      expect(nowInstant(tz)).toMatch(/^\d{4}-\d{2}-\d{2}T/);
    }
  });

  it('builds one formatter per zone, however often it is asked (render calls it for every mail row and every key)', () => {
    nowIn('Asia/Tokyo');
    const made = vi.spyOn(Intl, 'DateTimeFormat');
    for (let i = 0; i < 200; i++) nowIn('Asia/Tokyo');
    expect(made).not.toHaveBeenCalled();
    made.mockRestore();
  });
});

describe('phonePeriodTitle', () => {
  it('is the month for a week in one month and a short range for one across two', () => {
    expect(phonePeriodTitle('2026-11-09', '2026-11-16')).toBe('November 2026');
    expect(phonePeriodTitle('2026-11-30', '2026-12-07')).toBe('30 Nov – 6 Dec');
    expect(phonePeriodTitle('2026-12-28', '2027-01-04')).toBe('28 Dec 2026 – 3 Jan 2027');
  });
});

describe('periodTitles and monthTitles', () => {
  it('give the forms of a period, longest first, so the bar can pick one that fits', () => {
    expect(periodTitles('2026-11-30', '2026-12-07')).toEqual(['30 November to 6 December 2026', '30 Nov – 6 Dec 2026', '30 Nov – 6 Dec']);
    expect(periodTitles('2026-11-09', '2026-11-16')[0]).toBe('9 to 15 November 2026');
    expect(periodTitles('2026-12-28', '2027-01-04')[1]).toBe('28 Dec 2026 – 3 Jan 2027');
    expect(periodTitles('2026-11-10', '2026-11-11')).toEqual(['10 November 2026', '10 Nov 2026', '10 Nov']);
    expect(monthTitles('2026-11-10')).toEqual(['November 2026', 'Nov 2026', 'Nov']);
  });
});
