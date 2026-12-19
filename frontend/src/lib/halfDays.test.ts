/**
 * @file halfDays.test.ts
 * @description The half-day grid from the seed's case: Pip's week from January has daycare Monday and Wednesday, Oma on the Tuesday and Thursday afternoons and home on Friday; the Tuesday and Thursday mornings are free. Taken cells cannot be chosen, chosen cells show, and the arrow keys skip the taken ones.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { CarePlan } from '@/api/careTypes';
import { cellState, halvesSummary, nextCell, pickedWeekdays, takenFromPlan, toggle } from './halfDays';

const plan = {
  usual: {
    A: { pip: [{ full: 'day' }, { pm: 'helper-ours' }, { full: 'day' }, { pm: 'helper-theirs' }, { full: 'home' }] },
    B: {},
  },
  weeks: 'every',
  careDaysPerWeek: 14,
  helperDays: [],
  nextAway: null,
  places: [],
} as unknown as CarePlan;

describe('the half-day grid', () => {
  const taken = takenFromPlan(plan, 'pip');

  it('reads what the plan holds, a full day taking both halves', () => {
    expect(taken[0]).toEqual({ am: 'day', pm: 'day' });
    expect(taken[1]).toEqual({ am: null, pm: 'helper-ours' });
    expect(taken[4]).toEqual({ am: 'home', pm: 'home' });
    expect(takenFromPlan(plan, 'nobody').every((d) => d.am === null && d.pm === null)).toBe(true);
  });

  it('tells taken, chosen and free apart', () => {
    const picks = toggle(taken, [], 2, 'am');
    expect(cellState(taken, picks, 1, 'am')).toBe('taken');
    expect(cellState(taken, picks, 2, 'am')).toBe('on');
    expect(cellState(taken, picks, 4, 'am')).toBe('free');
  });

  it('chooses and un-chooses a half, in week order, and never a taken one', () => {
    let picks = toggle(taken, [], 4, 'am');
    picks = toggle(taken, picks, 2, 'am');
    expect(picks).toEqual([{ weekday: 2, half: 'am' }, { weekday: 4, half: 'am' }]);
    expect(pickedWeekdays(picks)).toEqual([2, 4]);
    expect(toggle(taken, picks, 1, 'am')).toEqual(picks);
    expect(toggle(taken, picks, 2, 'am')).toEqual([{ weekday: 4, half: 'am' }]);
  });

  it('moves with the arrows over free cells only', () => {
    expect(nextCell(taken, { weekday: 2, half: 'am' }, 'ArrowRight')).toEqual({ weekday: 4, half: 'am' });
    expect(nextCell(taken, { weekday: 4, half: 'am' }, 'ArrowLeft')).toEqual({ weekday: 2, half: 'am' });
    expect(nextCell(taken, { weekday: 2, half: 'am' }, 'ArrowLeft')).toEqual({ weekday: 2, half: 'am' });
    expect(nextCell(taken, { weekday: 2, half: 'am' }, 'ArrowDown')).toEqual({ weekday: 2, half: 'am' });
    expect(nextCell(taken, { weekday: 2, half: 'am' }, 'ArrowUp')).toEqual({ weekday: 2, half: 'am' });
  });

  it('counts the half days and the hours', () => {
    expect(halvesSummary(2, 420)).toBe('2 half days · 7 hours a week');
    expect(halvesSummary(1, 210)).toBe('1 half day · 3.5 hours a week');
    expect(halvesSummary(0, 0)).toBe('No half days chosen');
  });
});
