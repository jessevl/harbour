/**
 * @file spanTimes.test.ts
 * @description The times of an event being written when its end may be on the next day: To before From ends the next day, moving From keeps the length past midnight, the When rows' end day follows, and the new-event draft keeps its end as minutes past 1440.
 */
import { describe, expect, it } from 'vitest';
import { clockEndSet, clockStartSet, draftTimesChanged, draftWhen, endAt, endsNextDay, fromMoved } from './spanTimes';

describe('a span in minutes', () => {
  it('ends the next day when To is before From', () => {
    expect(endAt(22 * 60, 6 * 60)).toBe(30 * 60);
    expect(endAt(9 * 60, 10 * 60)).toBe(10 * 60);
    expect(endsNextDay({ from: 23 * 60, to: 1440 })).toBe(true);
    expect(endsNextDay({ from: 9 * 60, to: 10 * 60 })).toBe(false);
  });

  it('keeps the length when From moves, past midnight too', () => {
    expect(fromMoved({ from: 9 * 60, to: 11 * 60 }, 23 * 60)).toEqual({ from: 23 * 60, to: 25 * 60 });
  });
});

describe('the When rows of one day', () => {
  const span = { day: '2026-11-11', endDay: '2026-11-11', start: '22:00', end: '23:00' };

  it('takes a To before From as the next day', () => {
    expect(clockEndSet(span, '06:00')).toEqual({ start: '22:00', end: '06:00', endDay: '2026-11-12' });
    expect(clockEndSet(span, '23:30')).toEqual({ start: '22:00', end: '23:30', endDay: '2026-11-11' });
  });

  it('moves the end with From, onto the next day when it passes midnight', () => {
    expect(clockStartSet(span, '23:30')).toEqual({ start: '23:30', end: '00:30', endDay: '2026-11-12' });
    expect(clockStartSet(span, '08:00')).toEqual({ start: '08:00', end: '09:00', endDay: '2026-11-11' });
  });
});

describe('the new-event draft', () => {
  const draft = { day: '2026-11-11', from: 23 * 60, to: 1440 };

  it('shows a slot to the bottom of the day as ending at 00:00 the next day', () => {
    expect(draftWhen(draft, undefined)).toEqual({ day: '2026-11-11', endDay: '2026-11-12', start: '23:00', end: '00:00' });
    expect(draftWhen({ day: '2026-11-11', from: null, to: null }, '2026-11-13')).toEqual({ day: '2026-11-11', endDay: '2026-11-13', start: '', end: '' });
  });

  it('writes the rows back as minutes after midnight of the start day', () => {
    expect(draftTimesChanged(draft, { start: '22:00', end: '06:00', endDay: '2026-11-12' })).toEqual({ day: '2026-11-11', from: 22 * 60, to: 30 * 60 });
    expect(draftTimesChanged(draft, { endDay: '2026-11-12', end: '02:00' })).toEqual({ day: '2026-11-11', from: 23 * 60, to: 26 * 60 });
    // The start of an overnight draft moves to another day and time and keeps its hour.
    expect(draftTimesChanged(draft, { day: '2026-11-13', start: '21:00' })).toEqual({ day: '2026-11-13', from: 21 * 60, to: 22 * 60 });
    expect(draftTimesChanged({ day: '2026-11-11', from: 540, to: 600 }, { day: '2026-11-12', endDay: '2026-11-12' })).toEqual({ day: '2026-11-12', from: 540, to: 600 });
  });
});
