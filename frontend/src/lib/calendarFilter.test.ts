/**
 * @file calendarFilter.test.ts
 * @description The People toggles switch people, not calendars: Everyone hides only the household's items that are for nobody, a kid's events on the Family calendar follow the kid, Work calendars have their own toggle. An event for several people is gray in every lane. The days an instance covers: every day of a timed event over midnight or several days, an end at 00:00 not counting, and how its time reads on each.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection, Instance } from '@/api/davTypes';
import { buildH3Range, H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import { applyViewMode, byDay, daysOf, DEFAULT_TOGGLES, forEveryone, partOnDay, timeOnDay, viewMode, visibleInstances } from './calendarFilter';

const answer = buildH3Range(H3_DEFAULT_PEOPLE);
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const titles = (instances: readonly Instance[]) => new Set(instances.map((i) => i.summary));
function must<T>(value: T | undefined): T {
  if (value === undefined) throw new Error('missing');
  return value;
}

describe('the Everyone toggle', () => {
  it('hides only the items on a Family calendar that are for nobody, and keeps the kids’ events', () => {
    const everyone = answer.instances.filter((i) => forEveryone(i, collections.find((c) => c.id === i.collection)));
    expect(everyone.length).toBeGreaterThan(0);
    const shown = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, everyone: false });
    expect(shown).toHaveLength(visibleInstances(answer.instances, collections, DEFAULT_TOGGLES).length - everyone.length);
    expect(titles(shown)).toContain('Swimming');
    expect(titles(shown)).toContain('Football');
    for (const item of everyone) expect(shown).not.toContain(item);
  });

  it('keeps a household item when every person is off, and hides it only through Everyone', () => {
    const allOff = { ...DEFAULT_TOGGLES, hiddenPeople: Object.values(H3_DEFAULT_PEOPLE) };
    const shown = visibleInstances(answer.instances, collections, allOff);
    expect(shown.length).toBeGreaterThan(0);
    expect(shown.every((i) => forEveryone(i, collections.find((c) => c.id === i.collection)))).toBe(true);
  });

  it('counts an event for named people on a Family calendar as theirs, not as everyone’s', () => {
    const dentist = must(answer.instances.find((i) => i.summary === 'Dentist'));
    expect(forEveryone(dentist, collections.find((c) => c.id === dentist.collection))).toBe(false);
  });
});

describe('Work calendars', () => {
  const work: CalCollection = { ...must(collections.find((c) => !c.family && c.computed === '')), id: 'work1', work: true };
  const base = must(answer.instances.find((i) => i.summary === 'Deep work'));
  const meeting: Instance = { ...base, key: 'w1', collection: 'work1', summary: 'Standup' };

  it('are in Everything by default, hidden when their own toggle is off, and follow their person', () => {
    const all = [...collections, work];
    expect(titles(visibleInstances([meeting], all, DEFAULT_TOGGLES)).has('Standup')).toBe(true);
    expect(titles(visibleInstances([meeting], all, { ...DEFAULT_TOGGLES, work: false })).has('Standup')).toBe(false);
    expect(visibleInstances([meeting], all, { ...DEFAULT_TOGGLES, hiddenPeople: meeting.lanes })).toHaveLength(0);
  });

  it('are the Work view with the person\'s own meetings and calls, not their plain events', () => {
    const own = must(collections.find((c) => !c.family && c.computed === '' && !c.work));
    const plain: Instance = { ...base, key: 'p1', collection: own.id, summary: 'Gym' };
    const meet: Instance = { ...base, key: 'p2', collection: own.id, summary: 'Sprint review', guests: 1 };
    const call: Instance = { ...base, key: 'p3', collection: own.id, summary: 'Call', video: 'https://meet.jit.si/x' };
    const toggles = applyViewMode(DEFAULT_TOGGLES, 'work', []);
    const shown = titles(visibleInstances([plain, meet, call, meeting], [...collections, work], toggles));
    expect([...shown].sort()).toEqual(['Call', 'Sprint review', 'Standup']);
    expect(viewMode(toggles, [])).toBe('work');
    expect(viewMode(applyViewMode(toggles, 'everything', []), [])).toBe('everything');
    expect(titles(visibleInstances([plain], collections, DEFAULT_TOGGLES)).has('Gym')).toBe(true);
  });
});

describe('the Care calendar', () => {
  const care: CalCollection = { ...must(collections.find((c) => c.computed === '')), id: 'care1', family: true, computed: 'care' };
  const base = must(answer.instances.find((i) => i.summary === 'Deep work'));
  const block: Instance = { ...base, key: 'c1', collection: 'care1', summary: 'Pip · Daycare', for: ['kid1'], lanes: ['kid1'] };
  const all = [...collections, care];

  it('never shows as events: its blocks are the care plan’s bands, and there is no Care toggle', () => {
    expect(visibleInstances([block], all, DEFAULT_TOGGLES)).toHaveLength(0);
    const dinners = { ...care, id: 'din1', computed: 'meals' };
    expect(visibleInstances([{ ...block, collection: 'din1' }], [...all, dinners], DEFAULT_TOGGLES)).toHaveLength(0);
  });
});

describe('the colour of an event for several people', () => {
  it('is gray, whichever lane shows it', () => {
    const dentist = must(answer.instances.find((i) => i.summary === 'Dentist'));
    expect(dentist.for).toHaveLength(2);
    expect(dentist.hue).toBe('gray');
    expect(must(answer.instances.find((i) => i.summary === 'Football')).hue).toBe('purple');
  });
});

describe('the days an instance covers', () => {
  const timed = (start: string, end: string) => ({ ...must(answer.instances.find((i) => !i.allDay)), key: start, start, end });
  const trip = timed('2026-11-13T18:00:00+01:00', '2026-11-15T16:00:00+01:00');

  it('lists a trip from Friday 18:00 to Sunday 16:00 on Saturday too, and one that started before the window', () => {
    const days = ['2026-11-09', '2026-11-10', '2026-11-13', '2026-11-14', '2026-11-15'];
    const night = timed('2026-11-08T22:00:00+01:00', '2026-11-10T06:00:00+01:00');
    const grouped = byDay([trip, night], days);
    expect(days.map((day) => (grouped.get(day) ?? []).length)).toEqual([1, 1, 1, 1, 1]);
  });

  it('keeps an evening that ends at midnight on its first day', () => {
    expect(daysOf(timed('2026-11-11T23:00:00+01:00', '2026-11-12T00:00:00+01:00'))).toEqual({ first: '2026-11-11', last: '2026-11-11' });
    expect(daysOf(timed('2026-11-11T22:00:00+01:00', '2026-11-12T06:00:00+01:00'))).toEqual({ first: '2026-11-11', last: '2026-11-12' });
  });

  it('says the time of each day: from the start, all day between, until the end', () => {
    expect(['2026-11-13', '2026-11-14', '2026-11-15'].map((day) => timeOnDay(trip, day))).toEqual(['from 18:00', 'All day', 'until 16:00']);
    expect(partOnDay(trip, '2026-11-14')).toBe('middle');
    expect(timeOnDay(timed('2026-11-11T16:45:00+01:00', '2026-11-11T18:15:00+01:00'), '2026-11-11')).toBe('16:45–18:15');
  });
});

describe('the Family calendars switch (the Work view)', () => {
  it('hides every event of a Family calendar and keeps the others', () => {
    const family = answer.instances.filter((i) => collections.find((c) => c.id === i.collection)?.family);
    expect(family.length).toBeGreaterThan(0);
    const shown = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, family: false });
    for (const item of family) expect(shown).not.toContain(item);
    expect(shown.length).toBeLessThan(visibleInstances(answer.instances, collections, DEFAULT_TOGGLES).length);
  });
});
