/**
 * @file lanes.test.ts
 * @description Lanes by who an event is for: Everyone holds the household's items only, with one adult too; an event for an adult and a helper is in both lanes; a helper has a lane only in a week with something for them; a personal event for nobody is its owner's; a person switched off has no lane, and Everyone off has none unless something falls back to it.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { DEFAULT_TOGGLES } from './calendarFilter';
import { EVERYONE_LANE, laneRows } from './lanes';

const person = (id: string, role: Person['role']): Person => ({ id, name: id, initial: id.slice(0, 1).toUpperCase(), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const collection = (id: string, over: Partial<CalCollection>): CalCollection => ({ id, kind: 'calendar', slug: id, name: id, hue: 'blue', description: '', owner: '', family: false, source: '', computed: '', component: 'VEVENT', work: false, leaveOut: false, readOnly: false, level: 'everything', order: 0, davPath: '', modseq: 1, ruleEpoch: 0, ...over });
const family = collection('family', { family: true });
const jellePersonal = collection('jp', { owner: 'jelle' });
const collections = [family, jellePersonal];

function event(key: string, over: Partial<Instance>): Instance {
  return { key, object: key, collection: 'family', recurrenceId: null, override: false, start: '2026-11-10T09:00:00+01:00', end: '2026-11-10T10:00:00+01:00', allDay: false, summary: key, for: [], car: false, lanes: [], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null, ...over };
}

const keys = (rows: ReturnType<typeof laneRows>, lane: string) => (rows.items.get(lane) ?? []).map((i) => i.key);
const ids = (rows: ReturnType<typeof laneRows>) => rows.lanes.map((l) => l.id);

describe('laneRows', () => {
  it('puts only household items under Everyone, also with one adult', () => {
    const people = [person('jelle', 'adult'), person('tim', 'kid')];
    const bins = event('bins', { lanes: ['jelle', 'tim'] });
    const dentist = event('dentist', { for: ['jelle'], lanes: ['jelle'] });
    const rows = laneRows([person('jelle', 'adult')], [bins, dentist], collections, DEFAULT_TOGGLES);
    expect(keys(rows, EVERYONE_LANE)).toEqual(['bins']);
    expect(keys(rows, 'jelle')).toEqual(['dentist']);
    expect(ids(laneRows(people, [bins], collections, DEFAULT_TOGGLES))).toEqual(['jelle', 'tim', EVERYONE_LANE]);
  });

  it('puts an event for an adult and a contact in both lanes, and gives a contact a lane only when they have something', () => {
    const people = [person('jelle', 'adult'), person('mila', 'adult'), person('oma', 'contact')];
    const pickUp = event('pick', { for: ['jelle', 'oma'], lanes: ['jelle', 'oma'] });
    const rows = laneRows(people, [pickUp], collections, DEFAULT_TOGGLES);
    expect(ids(rows)).toEqual(['jelle', 'mila', 'oma', EVERYONE_LANE]);
    expect(keys(rows, 'jelle')).toEqual(['pick']);
    expect(keys(rows, 'oma')).toEqual(['pick']);
    expect(keys(rows, EVERYONE_LANE)).toEqual([]);
    expect(ids(laneRows(people, [], collections, DEFAULT_TOGGLES))).toEqual(['jelle', 'mila', EVERYONE_LANE]);
  });

  it('puts a personal event for nobody in its owner’s lane', () => {
    const rows = laneRows([person('jelle', 'adult'), person('mila', 'adult')], [event('gym', { collection: 'jp', lanes: ['jelle'] })], collections, DEFAULT_TOGGLES);
    expect(keys(rows, 'jelle')).toEqual(['gym']);
    expect(keys(rows, EVERYONE_LANE)).toEqual([]);
  });

  it('draws no lane for a person switched off, nor Everyone when it is off and holds nothing', () => {
    const people = [person('jelle', 'adult'), person('mila', 'adult')];
    const both = event('dinner', { for: ['jelle', 'mila'], lanes: ['jelle', 'mila'] });
    const rows = laneRows(people, [both], collections, { hiddenPeople: ['mila'], everyone: false });
    expect(ids(rows)).toEqual(['jelle']);
    expect(keys(rows, 'jelle')).toEqual(['dinner']);
    // Someone the household does not know: the event stays, under Everyone.
    const stranger = laneRows(people, [event('x', { for: ['gone'], lanes: ['gone'] })], collections, { hiddenPeople: [], everyone: false });
    expect(ids(stranger)).toEqual(['jelle', 'mila', EVERYONE_LANE]);
  });
});
