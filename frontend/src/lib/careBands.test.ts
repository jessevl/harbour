/**
 * @file careBands.test.ts
 * @description The care week's words in the calendar on the seed's Monday and Wednesday: half-day items per child in the kind's hue, the place's name when there is one, helpers' days, halves from the times when a block has none, a label that wins, and the away line of helpers and adults.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { CareBlock, CareDay } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { DEFAULT_AXIS } from '@/lib/careWeek';
import { peopleById } from '@/ui/care/careWords';
import { awayLines, childHalves } from './careBands';

const person = (id: string, name: string): Person => ({ id, name, initial: name[0] ?? '', hue: 'gray', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([person('j', 'Jelle'), person('n', 'Nina'), person('s', 'Tim'), person('p', 'Pip'), person('r', 'Oma Rie'), person('h', 'Opa Hans')]);
const block = (child: string, kind: CareBlock['kind'], from: string, to: string, extra: Partial<CareBlock> = {}): CareBlock => ({
  key: `2026-11-09/${child}/${from.replace(':', '')}`, child, kind, people: [], from, to, halves: [], label: '', where: '', event: null, rule: null, override: null, reason: null, state: null, ...extra,
});

const monday: CareDay = {
  date: '2026-11-09',
  blocks: [
    block('n', 'bso', '15:00', '18:00', { place: 'speelhoek', halves: ['pm'] }),
    block('n', 'school', '08:30', '15:00', { place: 'rozenhoek', halves: ['am'] }),
    block('p', 'day', '08:00', '18:00', { place: 'berkhof', halves: ['am', 'pm'] }),
  ],
  handoffs: [],
  helpers: [{ helpers: ['r', 'h'], state: 'free', entries: [] }],
};

describe('the care of a child in the calendar', () => {
  it('is an item per half day, in the kind’s hue, never timed', () => {
    expect(childHalves(monday, 'n', people, DEFAULT_AXIS)).toEqual([
      { key: 'care-2026-11-09-n-am', child: 'n', block: '2026-11-09/n/0830', words: 'School', hue: 'yellow', part: 'am' },
      { key: 'care-2026-11-09-n-pm', child: 'n', block: '2026-11-09/n/1500', words: 'After-school', hue: 'green', part: 'pm' },
    ]);
  });

  it('is one item when both halves are the same care', () => {
    expect(childHalves(monday, 'p', people, DEFAULT_AXIS)).toEqual([{ key: 'care-2026-11-09-p-day', child: 'p', block: '2026-11-09/p/0800', words: 'Daycare', hue: 'green', part: 'day' }]);
    expect(childHalves(monday, 's', people, DEFAULT_AXIS)).toEqual([]);
  });

  it('says the place by its name, and helpers, labels and halves from the times', () => {
    const wednesday: CareDay = {
      date: '2026-11-11',
      blocks: [block('s', 'helper-theirs', '12:30', '18:00', { people: ['r', 'h'] }), block('s', 'school', '08:30', '12:30'), block('n', 'school', '08:30', '14:30', { label: 'Sports day', halves: ['am'] })],
      handoffs: [],
      helpers: [{ helpers: ['r', 'h'], state: 'away', entries: [] }],
    };
    expect(childHalves(wednesday, 's', people, DEFAULT_AXIS).map((i) => i.words)).toEqual(['School', 'At Oma’s']);
    expect(childHalves(wednesday, 'n', people, DEFAULT_AXIS).map((i) => i.words)).toEqual(['Sports day']);
    expect(childHalves(monday, 'n', people, DEFAULT_AXIS, new Map([['rozenhoek', 'De Rozenhoek']])).map((i) => i.words)).toEqual(['De Rozenhoek', 'After-school']);
    expect(awayLines(wednesday, people)).toEqual(['Oma and Opa away']);
    expect(awayLines(monday, people)).toEqual([]);
  });

  it('adds the adults who are away, on a care day or on a day without care', () => {
    const wednesday: CareDay = { date: '2026-11-11', blocks: [], handoffs: [], helpers: [{ helpers: ['r', 'h'], state: 'away', entries: [] }] };
    expect(awayLines(wednesday, people, ['j'])).toEqual(['Oma and Opa away', 'Jelle away']);
    expect(awayLines(monday, people, ['j', 'n'])).toEqual(['Jelle and Nina away']);
    expect(awayLines(undefined, people, ['j'])).toEqual(['Jelle away']);
    expect(awayLines(undefined, people)).toEqual([]);
  });
});
