/**
 * @file printSheet.test.ts
 * @description The printed days: all-day items first then by time, times in words, initials of the people, holidays and birthdays of the day, and an empty day.
 */
import { describe, expect, it } from 'vitest';
import type { Birthday, Holiday, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { printDays } from './printSheet';

const person = (id: string, initial: string) => ({ id, name: initial, initial, hue: 'blue', role: 'adult' }) as unknown as Person;
const people = [person('j', 'J'), person('m', 'M')];
const at = (key: string, summary: string, start: string, end: string, extra: Partial<Instance> = {}) =>
  ({ key, summary, start: `2026-11-10T${start}:00+01:00`, end: `2026-11-10T${end}:00+01:00`, allDay: false, for: [], lanes: [], ...extra }) as unknown as Instance;

describe('printDays', () => {
  it('lists a day all-day first, then by time, with times and initials', () => {
    const items = [
      at('b', 'Lunch', '12:00', '13:00', { for: ['j', 'm'] }),
      at('a', 'Standup', '09:00', '09:15', { lanes: ['m'] }),
      at('c', 'Bins', '00:00', '00:00', { allDay: true, start: '2026-11-10T00:00:00+01:00', end: '2026-11-11T00:00:00+01:00' }),
    ];
    const [day] = printDays(['2026-11-10'], items, people, [], []);
    expect(day?.items.map((i) => [i.title, i.time, i.who])).toEqual([
      ['Bins', 'All day', ''],
      ['Standup', '09:00–09:15', 'M'],
      ['Lunch', '12:00–13:00', 'J M'],
    ]);
  });

  it('carries the holidays and birthdays of the day and leaves other days empty', () => {
    const holidays = [{ date: '2026-11-10', name: 'Sint Maarten' }] as Holiday[];
    const birthdays = [{ date: '2026-11-10', name: 'Oma Rie', shortName: 'Oma', turns: 80 }] as unknown as Birthday[];
    const days = printDays(['2026-11-10', '2026-11-11'], [], people, holidays, birthdays);
    expect(days[0]).toMatchObject({ holidays: ['Sint Maarten'], birthdays: ['Oma turns 80'] });
    expect(days[1]).toEqual({ day: '2026-11-11', holidays: [], birthdays: [], items: [] });
  });
});
