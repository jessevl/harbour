/**
 * @file freeBusy.test.ts
 * @description Free and busy: a person's busy stretches come from every calendar of theirs (a work meeting seen only as busy says "Busy"), leave out free and cancelled events, the household's own items and the event being planned, and clip events that run over midnight; the car's other users while an event needs it; every clash both ways; and the words of a clash.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { busyOn, carClashes, carClashWords, carUsesDuring, overlapping, stretchWords } from './freeBusy';

const base: Instance = { key: 'a', object: 'a', collection: 'mine', recurrenceId: null, override: false, start: '2026-11-10T09:00:00+01:00', end: '2026-11-10T10:00:00+01:00', allDay: false, summary: 'Thing', for: [], car: false, lanes: ['mila'], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null };
const at = (key: string, from: string, to: string, over: Partial<Instance> = {}): Instance => ({ ...base, key, object: key, start: `2026-11-10T${from}:00+01:00`, end: `2026-11-10T${to}:00+01:00`, ...over });
const collections = [
  { id: 'mine', family: false, owner: 'mila', computed: '', work: false },
  { id: 'work', family: false, owner: 'mila', computed: '', work: true },
  { id: 'family', family: true, owner: '', computed: '', work: false },
] as CalCollection[];
const person = (id: string, name: string): Person => ({ id, name, initial: name.slice(0, 1), hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('jelle', 'Jelle'), person('mila', 'Mila')];

describe('busyOn', () => {
  it('counts an opaque all-day event as busy for each of its days, unless it is marked free (the server answers transparent for an all-day event without TRANSP)', () => {
    const trip = { ...base, key: 'trip', summary: 'Trip', start: '2026-11-10T00:00:00+01:00', end: '2026-11-12T00:00:00+01:00', allDay: true };
    const list = [trip, { ...trip, key: 'free', transp: 'transparent' as const }];
    expect(busyOn(list, collections, 'mila', '2026-11-10')).toEqual([{ key: 'trip', from: 0, to: 1440, label: 'Trip' }]);
    expect(busyOn(list, collections, 'mila', '2026-11-11')).toEqual([{ key: 'trip', from: 0, to: 1440, label: 'Trip' }]);
    expect(busyOn(list, collections, 'mila', '2026-11-12')).toEqual([]);
    expect(busyOn(list, collections, 'jelle', '2026-11-10')).toEqual([]);
  });

  it('counts travel that begins the evening before as busy until midnight', () => {
    const early = at('early', '00:15', '01:00', { travel: 30, summary: 'Flight', start: '2026-11-11T00:15:00+01:00', end: '2026-11-11T01:00:00+01:00' });
    expect(busyOn([early], collections, 'mila', '2026-11-10')).toEqual([{ key: 'early', from: 1425, to: 1440, label: 'Flight' }]);
  });

  it('lists a work meeting seen only as busy, titled events by their title', () => {
    const list = [at('m', '09:00', '10:30', { collection: 'work', level: 'busy', summary: 'Busy' }), at('d', '14:00', '15:00', { summary: 'Dentist', level: 'titles' })];
    expect(busyOn(list, collections, 'mila', '2026-11-10')).toEqual([
      { key: 'm', from: 540, to: 630, label: 'Busy' },
      { key: 'd', from: 840, to: 900, label: 'Dentist' },
    ]);
    expect(busyOn(list, collections, 'jelle', '2026-11-10')).toEqual([]);
  });

  it('leaves out free and cancelled events, the household’s own items and the event being planned', () => {
    const list = [
      at('free', '09:00', '10:00', { transp: 'transparent' }),
      at('off', '09:00', '10:00', { status: 'cancelled' }),
      at('bins', '07:00', '07:30', { collection: 'family', lanes: ['jelle', 'mila'] }),
      at('self', '11:00', '12:00'),
    ];
    expect(busyOn(list, collections, 'mila', '2026-11-10', 'self')).toEqual([]);
    expect(busyOn([at('pick', '16:00', '16:15', { collection: 'family', for: ['mila'], lanes: ['mila'] })], collections, 'mila', '2026-11-10')).toHaveLength(1);
  });

  it('clips an event that runs over midnight to the day asked for', () => {
    const late = { ...base, key: 'late', start: '2026-11-09T23:00:00+01:00', end: '2026-11-10T01:00:00+01:00' };
    expect(busyOn([late], collections, 'mila', '2026-11-10')).toEqual([{ key: 'late', from: 0, to: 60, label: 'Thing' }]);
    expect(busyOn([late], collections, 'mila', '2026-11-09')).toEqual([{ key: 'late', from: 1380, to: 1440, label: 'Thing' }]);
    const toMidnight = { ...base, key: 'm', start: '2026-11-09T22:00:00+01:00', end: '2026-11-10T00:00:00+01:00' };
    expect(busyOn([toMidnight], collections, 'mila', '2026-11-10')).toEqual([]);
  });

  it('finds the stretches that overlap a time', () => {
    const list = busyOn([at('a', '09:00', '10:30'), at('b', '11:00', '12:00')], collections, 'mila', '2026-11-10');
    expect(overlapping(list, 600, 660).map((s) => s.key)).toEqual(['a']);
    expect(overlapping(list, 630, 660)).toEqual([]);
    expect(stretchWords(540, 630)).toBe('09:00–10:30');
    expect(stretchWords(1380, 1440)).toBe('23:00–24:00');
  });
});

describe('the car', () => {
  const mila = at('mila-car', '08:30', '10:00', { car: true, for: ['mila'], lanes: ['mila'] });
  const jelle = at('jelle-car', '09:00', '09:30', { car: true, for: ['jelle'], lanes: ['jelle'] });
  const later = at('later', '10:00', '11:00', { car: true, for: ['jelle'], lanes: ['jelle'] });
  const noCar = at('walk', '09:00', '10:00', { for: ['jelle'], lanes: ['jelle'] });

  it('lists who else needs it during a time, not counting the event itself', () => {
    expect(carUsesDuring([mila, jelle, later, noCar], '2026-11-10T09:15:00+01:00', '2026-11-10T09:45:00+01:00', 'jelle-car').map((u) => u.key)).toEqual(['mila-car']);
  });

  it('marks both events of a clash and leaves touching ones alone', () => {
    const clashes = carClashes([mila, jelle, later, noCar]);
    expect([...clashes.keys()].sort()).toEqual(['jelle-car', 'mila-car']);
    expect(clashes.get('jelle-car')?.map((u) => u.key)).toEqual(['mila-car']);
    expect(clashes.has('later')).toBe(false);
  });

  it('says who also needs the car and when', () => {
    const [use] = carUsesDuring([mila], jelle.start, jelle.end);
    if (!use) throw new Error('no clash');
    expect(carClashWords(use, people)).toBe('Mila also needs the car 08:30–10:00');
    const both = carUsesDuring([{ ...mila, for: ['jelle', 'mila'] }], jelle.start, jelle.end)[0];
    if (!both) throw new Error('no clash');
    expect(carClashWords(both, people)).toBe('Jelle and Mila also need the car 08:30–10:00');
    const market = carUsesDuring([{ ...mila, for: [], lanes: ['jelle', 'mila'], summary: 'Market', allDay: true }], jelle.start, jelle.end)[0];
    if (!market) throw new Error('no clash');
    expect(carClashWords(market, people)).toBe('“Market” also needs the car all day');
  });
});

describe('travel time counts as busy', () => {
  it('starts a person’s busy stretch before the event by its travel', () => {
    const instance = { key: 'k', object: 'o', collection: 'c', recurrenceId: null, override: false, start: '2026-11-10T09:00:00+01:00', end: '2026-11-10T10:00:00+01:00', allDay: false, summary: 'Dentist', for: [], car: false, travel: 30, lanes: ['p'], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null } as unknown as Instance;
    expect(busyOn([instance], [], 'p', '2026-11-10').map((s) => [s.from, s.to])).toEqual([[510, 600]]);
    expect(busyOn([{ ...instance, travel: 0 }], [], 'p', '2026-11-10').map((s) => [s.from, s.to])).toEqual([[540, 600]]);
  });
});
