/**
 * @file movedRedirect.test.ts
 * @description Where each moved address leads: the plan to Settings › Care plan, a day of care or dinner to that day on the calendar, anything else that was Care, Meals or Family to the calendar.
 */
import { describe, expect, it } from 'vitest';
import { movedRedirect, movedSearch } from './movedRedirect';

describe('movedRedirect', () => {
  it.each([
    ['care', {}, '/settings/care-plan'],
    ['care/', {}, '/settings/care-plan'],
    ['care/plan', {}, '/settings/care-plan'],
    ['care', { day: '2026-11-12' }, '/calendar?date=2026-11-12'],
    ['care/today', {}, '/calendar'],
    ['care/today', { date: '2026-11-11' }, '/calendar?date=2026-11-11'],
    ['meals', {}, '/calendar'],
    ['meals', { week: '2026-11-09', day: '2026-11-14' }, '/calendar?date=2026-11-14'],
    ['meals', { week: '2026-11-09' }, '/calendar?date=2026-11-09'],
    ['family', {}, '/calendar'],
    ['family/today', {}, '/calendar'],
    ['family/meals', {}, '/calendar'],
    ['family/care', {}, '/settings/care-plan'],
    ['family/care/plan', {}, '/settings/care-plan'],
    ['family/care/today', {}, '/calendar'],
    ['family/something', {}, '/calendar'],
  ])('/%s %o goes to %s', (path, search, to) => {
    expect(movedRedirect(path, search)).toBe(to);
  });

  it('keeps only real dates from the search', () => {
    expect(movedSearch({ date: '2026-11-11', day: 'soon', week: 12, edit: 'swap' })).toEqual({ date: '2026-11-11' });
  });
});
