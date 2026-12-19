/**
 * @file agenda.test.ts
 * @description The Agenda's rows: days with something on in order, all-day before timed, a multi-day event (all-day or timed, also one that started before the window) on each of its days, public holidays, birthdays, planned dinners (an empty record is not one) and care lines counting as something on, runs of empty days folded into one row, and search hits grouped by day in the order they come.
 */
import { describe, expect, it } from 'vitest';
import type { Birthday, Instance, Meal } from '@/api/davTypes';
import { buildAgenda, planned } from './agenda';

function event(key: string, start: string, end: string, extra: Partial<Instance> = {}): Instance {
  return { key, object: key, collection: 'fam', recurrenceId: null, override: false, start, end, allDay: false, summary: key, for: [], car: false, lanes: [], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null, ...extra };
}

const meal = (date: string, extra: Partial<Meal> = {}): Meal => ({ id: `m-${date}`, date, dish: 'Pasta', cook: '', verb: 'cooks', anyone: false, noCooking: false, reason: '', ...extra });
const birthday = (date: string): Birthday => ({ card: `c-${date}`, book: 'b', name: 'Opa Jansen', shortName: 'Opa', date, turns: 74, user: '' });

const base = { from: '2026-11-09', to: '2026-11-16', instances: [], birthdays: [], meals: [], care: new Map<string, readonly string[]>() };

describe('buildAgenda', () => {
  it('folds the days with nothing on into runs', () => {
    const rows = buildAgenda({ ...base, instances: [event('a', '2026-11-10T09:00:00+01:00', '2026-11-10T10:00:00+01:00'), event('b', '2026-11-13T09:00:00+01:00', '2026-11-13T10:00:00+01:00')] });
    expect(rows.map((r) => (r.kind === 'day' ? r.date : `quiet ${r.from}..${r.to} (${r.days})`))).toEqual([
      'quiet 2026-11-09..2026-11-09 (1)',
      '2026-11-10',
      'quiet 2026-11-11..2026-11-12 (2)',
      '2026-11-13',
      'quiet 2026-11-14..2026-11-15 (2)',
    ]);
  });

  it('lists all-day first, then by start', () => {
    const rows = buildAgenda({
      ...base,
      instances: [event('late', '2026-11-10T15:00:00+01:00', '2026-11-10T16:00:00+01:00'), event('early', '2026-11-10T08:00:00+01:00', '2026-11-10T09:00:00+01:00'), event('trip', '2026-11-10T00:00:00+01:00', '2026-11-11T00:00:00+01:00', { allDay: true })],
    });
    const day = rows.find((r) => r.kind === 'day');
    expect(day?.kind === 'day' && day.events.map((e) => e.key)).toEqual(['trip', 'early', 'late']);
  });

  it('puts a multi-day all-day event on each of its days', () => {
    const rows = buildAgenda({ ...base, instances: [event('camp', '2026-11-11T00:00:00+01:00', '2026-11-14T00:00:00+01:00', { allDay: true })] });
    expect(rows.flatMap((r) => (r.kind === 'day' ? [r.date] : []))).toEqual(['2026-11-11', '2026-11-12', '2026-11-13']);
  });

  it('puts a timed event over several days on each of its days, also one that started before the window', () => {
    const rows = buildAgenda({ ...base, instances: [event('trip', '2026-11-13T18:00:00+01:00', '2026-11-15T16:00:00+01:00'), event('night', '2026-11-08T22:00:00+01:00', '2026-11-09T06:00:00+01:00')] });
    const days = rows.flatMap((r) => (r.kind === 'day' ? [`${r.date} ${r.events.map((e) => e.key).join(',')}`] : []));
    expect(days).toEqual(['2026-11-09 night', '2026-11-13 trip', '2026-11-14 trip', '2026-11-15 trip']);
  });

  it('counts birthdays, a planned dinner and care as something on, but not an empty dinner record', () => {
    const rows = buildAgenda({
      ...base,
      birthdays: [birthday('2026-11-10')],
      meals: [meal('2026-11-11'), meal('2026-11-12', { dish: '' })],
      care: new Map([['2026-11-13', ['Nina: school']]]),
    });
    const days = rows.flatMap((r) => (r.kind === 'day' ? [r] : []));
    expect(days.map((r) => r.date)).toEqual(['2026-11-10', '2026-11-11', '2026-11-13']);
    expect(days[1]?.meal?.dish).toBe('Pasta');
  });

  it('counts a public holiday as something on and lists it on its day', () => {
    const rows = buildAgenda({ ...base, holidays: [{ date: '2026-11-11', name: 'Sint-Maarten', note: '', country: 'NL' }] });
    const days = rows.flatMap((r) => (r.kind === 'day' ? [r] : []));
    expect(days.map((r) => [r.date, r.holidays.map((h) => h.name)])).toEqual([['2026-11-11', ['Sint-Maarten']]]);
  });

  it('is one quiet run for a window with nothing, and nothing for an empty window', () => {
    expect(buildAgenda(base)).toEqual([{ kind: 'quiet', from: '2026-11-09', to: '2026-11-15', days: 7 }]);
    expect(buildAgenda({ ...base, to: base.from })).toEqual([]);
  });
});

describe('planned', () => {
  it('is a dish, anyone or no cooking', () => {
    expect(planned(meal('d'))).toBe(true);
    expect(planned(meal('d', { dish: '', anyone: true }))).toBe(true);
    expect(planned(meal('d', { dish: '', noCooking: true }))).toBe(true);
    expect(planned(meal('d', { dish: '' }))).toBe(false);
    expect(planned(undefined)).toBe(false);
  });
});

