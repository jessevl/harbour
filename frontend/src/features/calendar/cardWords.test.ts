/**
 * @file cardWords.test.ts
 * @description The card's day and time line.
 */
import { describe, expect, it } from 'vitest';
import { whenLine } from './cardWords';

describe('whenLine', () => {
  it('puts the day and the range on one line', () => {
    expect(whenLine({ day: '2026-12-09', endDay: '2026-12-09', start: '16:00', end: '17:00' })).toBe('Wed 9 Dec · 16:00–17:00');
  });
  it('names both days for an event over midnight', () => {
    expect(whenLine({ day: '2026-12-09', endDay: '2026-12-10', start: '22:00', end: '01:00' })).toBe('Wed 9 Dec 22:00 – Thu 10 Dec 01:00');
  });
  it('says all day, with the end day exclusive as the draft holds it', () => {
    expect(whenLine({ day: '2026-12-09', endDay: '2026-12-10', start: '', end: '' })).toBe('Wed 9 Dec · all day');
    expect(whenLine({ day: '2026-12-09', endDay: '2026-12-12', start: '', end: '' })).toBe('Wed 9 – Fri 11 Dec · all day');
  });
});
