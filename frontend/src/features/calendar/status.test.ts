/**
 * @file status.test.ts
 * @description The status line counts the seed's week from the shared fixture (23 events, 6 of 7 dinners planned), follows the People toggles, ignores cancelled instances and computed calendars, and says it in words; it counts the drop-offs and pick-ups without a person.
 */
import { describe, expect, it } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import { DEFAULT_TOGGLES, visibleInstances } from '@/lib/calendarFilter';
import { computeStatus, openHandoffs, statusParts } from './status';

const answer = buildH3Range(H3_DEFAULT_PEOPLE);
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const computed = new Set(collections.filter((c) => c.computed !== '').map((c) => c.id));
const count = (instances = answer.instances) => computeStatus(instances, answer.meals, answer.from, answer.to, computed);

describe('the status line of the seed week', () => {
  it('counts 23 events and 6 of 7 dinners, as the fixture and the server say', () => {
    const status = count();
    expect(status).toEqual({ events: 23, dinners: { days: 7, planned: 6 } });
    expect(status).toEqual(answer.status);
    expect(statusParts(status).join(' · ')).toBe('23 events · 6 of 7 dinners planned');
  });

  it('counts the same through the default People toggles (Work calendars off hides nothing of the week)', () => {
    expect(count(visibleInstances(answer.instances, collections, DEFAULT_TOGGLES)).events).toBe(23);
  });

  it('follows the toggles: switching Tim off takes his events with him', () => {
    const shown = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, hiddenPeople: [H3_DEFAULT_PEOPLE.tim] });
    const status = count(shown);
    // Tim's paper bin (all-day) and football go; the dentist is also Jelle's and stays.
    expect(status.events).toBe(21);
  });

  it('leaves out cancelled instances and the computed calendars', () => {
    const football = answer.instances.find((i) => i.summary === 'Football');
    if (!football) throw new Error('no football');
    const cancelled = answer.instances.map((i) => (i.key === football.key ? { ...i, status: 'cancelled' as const } : i));
    expect(count(cancelled).events).toBe(22);
    const inMeals = answer.instances.map((i) => (i.key === football.key ? { ...i, collection: collections.find((c) => c.computed === 'meals')?.id ?? '' } : i));
    expect(count(inMeals).events).toBe(22);
  });

  it('says one event and one day in the singular', () => {
    expect(statusParts({ events: 1, dinners: { days: 1, planned: 0 } })).toEqual(['1 event', '0 of 1 dinner planned']);
    expect(statusParts({ events: 2, dinners: { days: 7, planned: 7 } })).toEqual(['2 events', '7 of 7 dinners planned']);
  });
});

describe('drop-offs and pick-ups without a person', () => {
  const base = answer.instances[0];
  it('counts them by kind and goes to the first', () => {
    if (!base) throw new Error('the fixture has no instances');
    const pick = { ...base, key: 'p1', start: '2026-11-11T16:45:00+01:00', open: true, handoff: 'pick' as const };
    const drop = { ...base, key: 'd1', start: '2026-11-10T08:25:00+01:00', open: true, handoff: 'drop' as const };
    const set = { ...base, key: 'p2', handoff: 'pick' as const };
    expect(openHandoffs([set])).toBeNull();
    expect(openHandoffs([pick, set])).toEqual({ text: '1 pick-up without a person', first: 'p1' });
    expect(openHandoffs([pick, drop, { ...pick, key: 'p3' }])).toEqual({ text: '1 drop-off and 2 pick-ups without a person', first: 'd1' });
  });
});
