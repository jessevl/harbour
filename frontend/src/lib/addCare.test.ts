/**
 * @file addCare.test.ts
 * @description the seed's case turned into rules: Pip's spring pre-school on Tuesday and Thursday mornings becomes two rules with the place's hours (08:30 to 12:00), the drop-off 08:25 and the pick-up 12:00 for Oma; the times of a block without hours come from the care day; the preview waits 200 ms after the last change.
 * Used by: the test run.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CarePlace, CareSettings } from '@/api/careTypes';
import { PREVIEW_DEBOUNCE_MS, blockTimes, clampMinutes, debounced, defaultHandoff, readyToPreview, rulesFromChoices, type AddCareChoices } from './addCare';

const day: CareSettings['day'] = { start: '08:00', midday: '12:30', end: '18:00', weekdays: [1, 2, 3, 4, 5] };
const preschool = { id: 'pre1', hours: [{ weekdays: [2, 4], from: '08:30', to: '12:00' }] } as unknown as CarePlace;

const choices: AddCareChoices = {
  child: 'pip',
  kind: 'pre',
  place: 'pre1',
  people: [],
  picks: [{ weekday: 2, half: 'am' }, { weekday: 4, half: 'am' }],
  weeks: 'every',
  start: '2027-01-04',
  end: '2027-07-09',
  termOnly: true,
  handoffs: {
    2: { dropBy: 'mila', dropTime: '08:25', dropMinutes: 15, pickBy: 'rie', pickTime: '12:00', pickMinutes: 15 },
    4: { dropBy: 'mila', dropTime: '08:25', dropMinutes: 15, pickBy: 'rie', pickTime: '12:00', pickMinutes: 15 },
  },
};

describe('the rules Add care makes', () => {
  it('makes one rule per chosen weekday with the place’s hours and the handoffs', () => {
    const rules = rulesFromChoices(choices, [preschool], day);
    expect(rules).toHaveLength(2);
    expect(rules[0]).toEqual({
      child: 'pip', weekday: 2, kind: 'pre', place: 'pre1', halves: ['am'], from: '08:30', to: '12:00', weeks: 'every', start: '2027-01-04', end: '2027-07-09', termOnly: true,
      drop: { time: '08:25', by: 'mila', minutes: 15 }, pick: { time: '12:00', by: 'rie', minutes: 15 },
    });
    expect(rules[1]?.weekday).toBe(4);
  });

  it('sends how long the drop-off and the pick-up take, kept between 5 and 120', () => {
    const rules = rulesFromChoices({ ...choices, handoffs: { 2: { dropBy: 'mila', dropTime: '08:25', dropMinutes: 10, pickBy: 'rie', pickTime: '12:00', pickMinutes: 500 } } }, [preschool], day);
    expect(rules[0]?.drop).toEqual({ time: '08:25', by: 'mila', minutes: 10 });
    expect(rules[0]?.pick).toEqual({ time: '12:00', by: 'rie', minutes: 120 });
    expect(clampMinutes(1)).toBe(5);
    expect(clampMinutes(Number.NaN)).toBe(15);
  });

  it('puts both halves of a day in one rule', () => {
    const both = rulesFromChoices({ ...choices, picks: [{ weekday: 2, half: 'am' }, { weekday: 2, half: 'pm' }], handoffs: {} }, [preschool], day);
    expect(both).toHaveLength(1);
    expect(both[0]).toMatchObject({ halves: ['am', 'pm'], from: '08:30', to: '12:00', drop: null, pick: null });
  });

  it('takes helpers and people instead of a place', () => {
    const rules = rulesFromChoices({ ...choices, kind: 'helper-ours', place: '', people: ['rie', 'hans'] }, [preschool], day);
    expect(rules[0]).toMatchObject({ kind: 'helper-ours', people: ['rie', 'hans'] });
    expect(rules[0]).not.toHaveProperty('place');
  });

  it('uses the care day’s halves where there are no hours', () => {
    expect(blockTimes(3, ['am'], undefined, day)).toEqual({ from: '08:00', to: '12:30' });
    expect(blockTimes(3, ['pm'], undefined, day)).toEqual({ from: '12:30', to: '18:00' });
    expect(blockTimes(3, ['am', 'pm'], preschool, day)).toEqual({ from: '08:00', to: '18:00' });
  });

  it('is ready when there is a child, a half, a start and a place or people', () => {
    expect(readyToPreview(choices)).toBe(true);
    expect(readyToPreview({ ...choices, picks: [] })).toBe(false);
    expect(readyToPreview({ ...choices, place: '' })).toBe(false);
    expect(readyToPreview({ ...choices, kind: 'home', place: '', people: [] })).toBe(false);
    expect(readyToPreview({ ...choices, kind: 'home', place: '', people: ['jelle'] })).toBe(true);
  });

  it('starts the handoffs from the plan: the usual drop-off, and the helper whose block follows', () => {
    const plan = { rules: [{ child: 'pip', weekday: 2, kind: 'helper-ours', people: ['rie', 'hans'], from: '12:00', to: '18:00', draft: false, drop: null, pick: null }] } as never;
    expect(defaultHandoff(plan, 'pip', 2, { from: '08:30', to: '12:00' }, 'jelle')).toEqual({ dropBy: 'jelle', dropTime: '08:25', dropMinutes: 15, pickBy: 'rie', pickTime: '12:00', pickMinutes: 15 });
    expect(defaultHandoff(null, 'pip', 4, { from: '08:30', to: '12:00' }, 'jelle').pickBy).toBeNull();
  });
});

describe('the preview’s debounce', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('asks once, 200 ms after the last change', () => {
    const run = vi.fn();
    const preview = debounced(run);
    preview.call(1);
    vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS - 1);
    preview.call(2);
    vi.advanceTimersByTime(PREVIEW_DEBOUNCE_MS - 1);
    expect(run).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(run).toHaveBeenCalledTimes(1);
    expect(run).toHaveBeenCalledWith(2);
  });

  it('can be cancelled', () => {
    const run = vi.fn();
    const preview = debounced(run);
    preview.call();
    preview.cancel();
    vi.advanceTimersByTime(1000);
    expect(run).not.toHaveBeenCalled();
  });
});
