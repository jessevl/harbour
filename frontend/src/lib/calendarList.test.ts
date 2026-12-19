/**
 * @file calendarList.test.ts
 * @description The Calendars section's rows: which collections are listed, their kind and icon, the order, short names, and when a calendar shows (its own switch, and Work calendars for a work calendar); and that a calendar that is off hides its events while combining with the People rule.
 */
import { describe, expect, it } from 'vitest';
import { buildH3Range, H3_COLLECTION_IDS, H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import { calendarRows, calendarShown, canShareAsLink, kindOf, shortName } from './calendarList';
import { DEFAULT_TOGGLES, visibleInstances } from './calendarFilter';

const collections = h3Collections(H3_DEFAULT_PEOPLE);
const me = H3_DEFAULT_PEOPLE.jelle;

describe('calendarRows', () => {
  it('lists yours, Family, others, work and birthdays, never dinners', () => {
    const rows = calendarRows(collections, me);
    expect(rows.map((r) => [r.collection.name, r.kind])).toEqual([
      ['Jelle', 'yours'],
      ['Family', 'family'],
      ['Mila', 'shared'],
      ['Work calendars', 'work'],
      ['Birthdays', 'birthdays'],
    ]);
    expect(rows.every((r) => r.icon && r.word)).toBe(true);
  });

  it('knows a feed and a connected calendar, and hides a calendar the person has no level for', () => {
    const base = collections[0];
    if (!base) throw new Error('missing');
    expect(kindOf({ ...base, source: 'ics' }, me)).toBe('feed');
    expect(kindOf({ ...base, source: 'google' }, me)).toBe('connected');
    expect(calendarRows([{ ...base, level: 'hidden' }], me)).toEqual([]);
  });

  it('shortens long names', () => {
    expect(shortName('A very long calendar name indeed').length).toBeLessThanOrEqual(22);
    expect(shortName('Family')).toBe('Family');
  });

  it('shows a work calendar only when Work calendars is on as well', () => {
    const work = calendarRows(collections, me).find((r) => r.kind === 'work');
    if (!work) throw new Error('missing');
    expect(calendarShown(work, [], false)).toBe(false);
    expect(calendarShown(work, [], true)).toBe(true);
    expect(calendarShown(work, [work.collection.id], true)).toBe(false);
  });
});

describe('a calendar that is off', () => {
  const answer = buildH3Range(H3_DEFAULT_PEOPLE);
  it('hides its events, and an event also needs its people on', () => {
    const all = visibleInstances(answer.instances, collections, DEFAULT_TOGGLES);
    const off = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, hiddenCalendars: [H3_COLLECTION_IDS.family] });
    expect(off.length).toBeLessThan(all.length);
    expect(off.some((i) => i.collection === H3_COLLECTION_IDS.family)).toBe(false);
    const both = visibleInstances(answer.instances, collections, { ...DEFAULT_TOGGLES, hiddenCalendars: [H3_COLLECTION_IDS.family], hiddenPeople: [H3_DEFAULT_PEOPLE.jelle] });
    expect(both.length).toBeLessThan(off.length);
  });
});

describe('canShareAsLink', () => {
  const rows = calendarRows(collections, me);
  const row = (name: string) => {
    const found = rows.find((r) => r.collection.name === name);
    if (!found) throw new Error(name);
    return found;
  };
  it('lets a person publish their own and an adult the Family calendar, nothing else', () => {
    expect(canShareAsLink(row('Jelle'), me, 'adult')).toBe(true);
    expect(canShareAsLink(row('Family'), me, 'adult')).toBe(true);
    expect(canShareAsLink(row('Family'), me, 'kid')).toBe(false);
    expect(canShareAsLink(row('Mila'), me, 'adult')).toBe(false);
    expect(canShareAsLink(row('Birthdays'), me, 'adult')).toBe(false);
    expect(canShareAsLink({ ...row('Jelle'), collection: { ...row('Jelle').collection, source: 'ics' } }, me, 'adult')).toBe(false);
  });
});

describe('the person\'s own calendar', () => {
  it('goes by "Your calendar" in its row, whatever its stored name, and others\' stay as named', () => {
    const own = { ...collections.find((c) => c.owner === me && !c.family)!, slug: 'personal', name: 'Personal' }; // eslint-disable-line @typescript-eslint/no-non-null-assertion -- the fixture has Jelle's calendar
    const rows = calendarRows([own, { ...own, id: 'x', owner: H3_DEFAULT_PEOPLE.mila, name: 'Personal' }], me);
    expect(rows.map((r) => [r.name, r.kind])).toEqual([['Your calendar', 'yours'], ['Personal', 'shared']]);
  });
});
