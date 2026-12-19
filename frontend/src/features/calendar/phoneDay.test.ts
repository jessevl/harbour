/**
 * @file phoneDay.test.ts
 * @description The phone's day list: a day with only all-day events, birthdays or public holidays is not "Nothing on this day.", Today's choice falls back to today when no day is picked, and a timed event over several days is on its middle day.
 */
import { describe, expect, it } from 'vitest';
import type { Birthday, Instance } from '@/api/davTypes';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { daysFrom } from '@/lib/calendarDates';
import { dayShape, groupHandoffs, minutesOnDay, ownersOf, phoneDay, stripDots } from './phoneDay';

const base = buildH3Range(H3_DEFAULT_PEOPLE).instances[0] as Instance;
const days = daysFrom('2026-11-09', 7);
const at = (key: string, start: string, end: string, allDay = false): Instance => ({ ...base, key, start, end, allDay });
const birthday: Birthday = { card: 'c', book: 'b', name: 'Opa', shortName: 'Opa', date: '2026-11-12', turns: 74, user: '' };

describe('phoneDay', () => {
  it('has something on a day with only an all-day event or a birthday', () => {
    const camp = at('camp', '2026-11-11T00:00:00+01:00', '2026-11-12T00:00:00+01:00', true);
    expect(phoneDay([camp], [], days, '2026-11-11', null, '')).toMatchObject({ day: '2026-11-11', nothing: false, timed: [] });
    expect(phoneDay([], [birthday], days, '2026-11-11', '2026-11-12', '').nothing).toBe(false);
    expect(phoneDay([], [], days, '2026-11-11', '2026-11-13', '').nothing).toBe(true);
  });

  it('lists the chosen day\'s public holidays and has something on with only a holiday', () => {
    const holiday = { date: '2026-11-13', name: 'Goede Vrijdag', note: 'Not a day off for everyone.', country: 'NL' };
    const day = phoneDay([], [], days, '2026-11-11', '2026-11-13', '', [holiday]);
    expect(day.holidays).toEqual([holiday]);
    expect(day.nothing).toBe(false);
    expect(phoneDay([], [], days, '2026-11-11', '2026-11-12', '', [holiday]).holidays).toEqual([]);
  });

  it('shows today when no day is picked, and the picked day while it is in the week', () => {
    expect(phoneDay([], [], days, '2026-11-11', null, '').day).toBe('2026-11-11');
    expect(phoneDay([], [], days, '2026-11-11', '2026-11-14', '').day).toBe('2026-11-14');
    expect(phoneDay([], [], days, '2026-11-20', '2026-11-30', '').day).toBe('2026-11-09');
  });

  it('lists a trip on its middle day', () => {
    const trip = at('trip', '2026-11-13T18:00:00+01:00', '2026-11-15T16:00:00+01:00');
    expect(phoneDay([trip], [], days, '2026-11-11', '2026-11-14', '').timed.map((i) => i.key)).toEqual(['trip']);
  });
});

describe('dayShape', () => {
  const day = '2026-11-11';
  const early = at('early', `${day}T08:00:00+01:00`, `${day}T09:00:00+01:00`);
  const running = at('running', `${day}T10:00:00+01:00`, `${day}T12:00:00+01:00`);
  const later = at('later', `${day}T15:00:00+01:00`, `${day}T16:00:00+01:00`);

  it('puts the now line between the past and the coming events and dims the ones that are over', () => {
    const shape = dayShape([later, early, running], day, day, 11 * 60);
    expect(shape.rows.map((r) => [r.instance.key, r.past])).toEqual([['early', true], ['running', false], ['later', false]]);
    expect(shape.nowAt).toBe(2);
  });
  it('puts the line first before the day starts and last when everything is over', () => {
    expect(dayShape([early, later], day, day, 7 * 60).nowAt).toBe(0);
    expect(dayShape([early, later], day, day, 20 * 60)).toMatchObject({ nowAt: 2 });
    expect(dayShape([early, later], day, day, 20 * 60).rows.every((r) => r.past)).toBe(true);
  });
  it('draws no line on another day, and dims a day that is over', () => {
    expect(dayShape([early], '2026-11-10', day, 600).nowAt).toBeNull();
    expect(dayShape([early], '2026-11-10', day, 600).rows[0]?.past).toBe(true);
    expect(dayShape([early], '2026-11-12', day, 600).rows[0]?.past).toBe(false);
    expect(dayShape([], day, day, 600).nowAt).toBeNull();
  });
  it('reads a trip’s minutes per day', () => {
    const trip = at('trip', '2026-11-13T18:00:00+01:00', '2026-11-15T16:00:00+01:00');
    expect(minutesOnDay(trip, '2026-11-13')).toEqual({ from: 1080, to: 1440 });
    expect(minutesOnDay(trip, '2026-11-14')).toEqual({ from: 0, to: 1440 });
    expect(minutesOnDay(trip, '2026-11-15')).toEqual({ from: 0, to: 960 });
  });
  it('names the owners of a row: who it is for, else the single lane', () => {
    const people = [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }] as never;
    expect(ownersOf({ for: ['b', 'a'], lanes: [] }, people).map((p) => p.id)).toEqual(['b', 'a']);
    expect(ownersOf({ for: [], lanes: ['a'] }, people).map((p) => p.id)).toEqual(['a']);
    expect(ownersOf({ for: [], lanes: ['a', 'b'] }, people)).toEqual([]);
  });
});

describe('stripDots', () => {
  const event = { handoff: undefined } as Pick<Instance, 'handoff'>;
  const drop = { handoff: 'drop' } as Pick<Instance, 'handoff'>;
  it('counts events one each, up to three, and nothing for an empty day', () => {
    expect(stripDots([])).toBe(0);
    expect(stripDots([event])).toBe(1);
    expect(stripDots([event, event, event, event, event])).toBe(3);
  });
  it('counts handoffs lightly: a day of pick-ups alone is one dot and they add little to a day with events', () => {
    expect(stripDots([drop, drop, drop, drop, drop, drop])).toBe(2);
    expect(stripDots([drop, drop])).toBe(1);
    expect(stripDots([event, drop, drop])).toBe(2);
    expect(stripDots([event, event, drop, drop, drop, drop])).toBe(3);
  });
});

describe('groupHandoffs', () => {
  const row = (key: string, handoff?: 'drop' | 'pick') => ({ past: false, instance: { key, ...(handoff ? { handoff } : {}) } as unknown as Instance });
  it('gathers the drop-offs and the pick-ups of a day, each into one entry where the first of them is', () => {
    const items = groupHandoffs([row('a', 'drop'), row('m'), row('b', 'drop'), row('c', 'pick'), row('d', 'pick'), row('e', 'drop')]);
    expect(items.map((i) => (i.kind === 'row' ? i.row.instance.key : `${i.handoff}:${i.rows.length}`))).toEqual(['drop:3', 'm', 'pick:2']);
  });
  it('leaves one handoff alone as an ordinary row', () => {
    expect(groupHandoffs([row('a', 'drop'), row('c', 'pick')]).every((i) => i.kind === 'row')).toBe(true);
  });
});
