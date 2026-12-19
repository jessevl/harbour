/**
 * @file carePlaces.test.ts
 * @description The words of the seed's cards from the seed's places: hours in a line, closed days and their sources, the next closed stretch, the helpers' usual days, the away stretch and the school year.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { awayWords, closedDaysWords, closedSourceWords, helperDayWords, hoursWords, nextClosedWords, schoolYear, weekdayWords } from './carePlaces';

describe('hours', () => {
  it('names runs of days with "to" and others with commas', () => {
    expect(weekdayWords([1, 2, 3, 4, 5])).toBe('Mon to Fri');
    expect(weekdayWords([1, 2, 4, 5])).toBe('Mon, Tue, Thu, Fri');
    expect(weekdayWords([2, 4])).toBe('Tue, Thu');
    expect(weekdayWords([1, 1, 2, 2, 3])).toBe('Mon to Wed');
  });

  it('puts the school’s hours in one line', () => {
    expect(hoursWords([{ weekdays: [1, 2, 4, 5], from: '08:30', to: '15:00' }, { weekdays: [3], from: '08:30', to: '12:30' }, { weekdays: [5], group: 'group 3', from: '08:30', to: '12:15' }])).toBe('Mon, Tue, Thu, Fri 08:30–15:00 · Wed till 12:30 · Fri group 3 till 12:15');
    expect(hoursWords([{ weekdays: [2, 4], from: '08:30', to: '12:00' }])).toBe('Tue, Thu 08:30–12:00');
    expect(hoursWords([])).toBe('No hours entered');
  });
});

describe('closed days', () => {
  const place = (closed: Partial<Parameters<typeof closedSourceWords>[0]['closed']>) => ({ closed: { calendar: '', termCalendar: false, like: '', days: [], ...closed } });

  it('says the days entered by hand', () => {
    expect(closedDaysWords([{ from: '2026-12-24', to: '2027-01-01', label: 'Christmas' }, { from: '2027-03-29', to: '2027-03-29', label: 'Easter Monday' }])).toBe('24 Dec to 1 Jan · Easter Monday');
  });

  it('says where closed days come from', () => {
    const names = new Map([['pl1', 'De Rozenhoek']]);
    expect(closedSourceWords(place({ termCalendar: true }), names)).toBe('Holidays and study days from the term calendar');
    expect(closedSourceWords(place({ like: 'pl1' }), names)).toBe('School holidays, as De Rozenhoek');
    expect(closedSourceWords(place({}), names)).toBe('No closed days entered');
  });

  it('words the next closed stretch', () => {
    expect(nextClosedWords({ from: '2026-12-19', to: '2027-01-03', label: 'Christmas break' })).toBe('Closed 19 Dec to 3 Jan · Christmas break');
    expect(nextClosedWords({ from: '2026-11-20', to: '2026-11-20', label: 'Study day' })).toBe('Closed 20 Nov · Study day');
    expect(nextClosedWords(null)).toBe('');
  });
});

describe('the helpers', () => {
  it('words their usual days and their away stretch', () => {
    expect(helperDayWords({ weekday: 2, kind: 'helper-ours', from: '12:00', to: '18:00' })).toBe('Tue at ours, 12:00 to 18:00');
    expect(helperDayWords({ weekday: 3, kind: 'helper-theirs', from: '12:30', to: '18:00' })).toBe('Wed at theirs, from 12:30');
    expect(awayWords({ helpers: [], from: '2026-11-23', to: '2026-12-06' })).toBe('Away 23 Nov to 6 Dec');
  });
});

describe('the school year', () => {
  it('runs from August to July', () => {
    expect(schoolYear('2026-11-09')).toBe('2026–27');
    expect(schoolYear('2027-03-01')).toBe('2026–27');
    expect(schoolYear('2027-08-01')).toBe('2027–28');
  });
});
