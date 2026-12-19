/**
 * @file isoWeek.test.ts
 * @description ISO 8601 week numbers around the new year: the days that belong to the neighbouring year's week, years with 53 weeks, a spread of ordinary days, and the number of a row of seven days from Monday or from Sunday.
 */
import { describe, expect, it } from 'vitest';
import { isoWeek, rowWeek } from './isoWeek';

describe('isoWeek', () => {
  it('knows an ordinary week', () => {
    expect(isoWeek('2026-11-09')).toBe(46);
    expect(isoWeek('2026-11-15')).toBe(46);
    expect(isoWeek('2026-11-16')).toBe(47);
  });

  it('puts the last days of December in week 1 of the next year', () => {
    expect(isoWeek('2024-12-29')).toBe(52);
    expect(isoWeek('2024-12-30')).toBe(1);
    expect(isoWeek('2025-12-29')).toBe(1);
    expect(isoWeek('2025-12-28')).toBe(52);
  });

  it('puts the first days of January in the last week of the old year', () => {
    expect(isoWeek('2021-01-01')).toBe(53);
    expect(isoWeek('2021-01-03')).toBe(53);
    expect(isoWeek('2021-01-04')).toBe(1);
    expect(isoWeek('2027-01-01')).toBe(53);
    expect(isoWeek('2023-01-01')).toBe(52);
  });

  it('has 53 weeks in 2020 and 2026', () => {
    expect(isoWeek('2020-12-31')).toBe(53);
    expect(isoWeek('2026-12-31')).toBe(53);
    expect(isoWeek('2019-12-31')).toBe(1);
  });

  it('handles leap day', () => {
    expect(isoWeek('2024-02-29')).toBe(9);
  });

  it('numbers a row by the week of most of its days: a row from Sunday has its Monday’s week', () => {
    expect(rowWeek('2026-11-09')).toBe(46);
    expect(rowWeek('2026-11-08')).toBe(46);
    expect(rowWeek('2026-11-15')).toBe(47);
    expect(rowWeek('2024-12-29')).toBe(1);
    expect(rowWeek('2020-12-27')).toBe(53);
  });
});
