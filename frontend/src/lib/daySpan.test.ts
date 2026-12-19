/**
 * @file daySpan.test.ts
 * @description The all-day quick add's days: ordered whichever way they are dragged, and said as the ghost shows them.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { spanBetween, spanLabel } from './daySpan';

describe('the days of an all-day quick add', () => {
  it('puts the earlier day first', () => {
    expect(spanBetween('2026-11-13', '2026-11-11')).toEqual({ day: '2026-11-11', endDay: '2026-11-13' });
  });

  it('says one day, days in one month and days across two', () => {
    expect(spanLabel({ day: '2026-11-11', endDay: '2026-11-11' })).toBe('Wed 11 Nov');
    expect(spanLabel({ day: '2026-11-11', endDay: '2026-11-13' })).toBe('Wed 11 – Fri 13 Nov');
    expect(spanLabel({ day: '2026-10-30', endDay: '2026-11-02' })).toBe('Fri 30 Oct – Mon 2 Nov');
  });
});
