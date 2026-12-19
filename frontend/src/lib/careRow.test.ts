/**
 * @file careRow.test.ts
 * @description The Care row's lines: the place per half day, the drop-off dot from the day's first drop and the pick-up dot from its last pick-up that include the child (none when the child has none), "?" for nobody, the asked look, handoffs of several children, and the sentence a line is named by.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { CareBlock, CareDay, Handoff } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { DEFAULT_AXIS } from '@/lib/careWeek';
import { peopleById } from '@/ui/care/careWords';
import { careRowLine } from './careRow';

const person = (id: string, name: string, role: Person['role'], hue: Person['hue']): Person => ({ id, name, initial: name[0] ?? '', hue, role, admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([person('j', 'Jelle', 'adult', 'blue'), person('m', 'Mila', 'adult', 'red'), person('o', 'Oma Rie', 'contact', 'green'), person('n', 'Nina', 'kid', 'yellow'), person('s', 'Tim', 'kid', 'purple')]);
const places = new Map([['rozenhoek', 'De Rozenhoek']]);
const block = (child: string, kind: CareBlock['kind'], from: string, to: string, extra: Partial<CareBlock> = {}): CareBlock => ({
  key: `2026-11-09/${child}/${from.replace(':', '')}`, child, kind, people: [], from, to, halves: [], label: '', where: '', event: null, rule: null, override: null, reason: null, state: null, ...extra,
});
const handoff = (kind: Handoff['kind'], time: string, by: string | null, children: string[], state: Handoff['state'] = 'set'): Handoff => ({ legs: [`${kind}${time}`], time, kind, by, children, at: [], where: '', event: null, state, doneAt: null, doneBy: null });

const day = (handoffs: Handoff[]): CareDay => ({
  date: '2026-11-09',
  blocks: [block('n', 'school', '08:30', '15:00', { place: 'rozenhoek', halves: ['am'] }), block('n', 'bso', '15:00', '18:00', { halves: ['pm'] }), block('s', 'helper-theirs', '13:00', '18:00', { people: ['o'], halves: ['pm'] })],
  handoffs,
  helpers: [],
});

describe('the Care row’s line of a child', () => {
  it('says the place per half and who drops off and picks up, from handoffs of several children', () => {
    const line = careRowLine(day([handoff('pick', '17:45', 'm', ['n', 's']), handoff('drop', '08:25', 'j', ['n', 's'])]), 'n', people, DEFAULT_AXIS, places);
    expect(line).toMatchObject({ words: 'De Rozenhoek · After-school', block: '2026-11-09/n/0830', hue: 'yellow', name: 'Nina', drop: { initial: 'J', hue: 'blue', asked: false }, pick: { initial: 'M', hue: 'red', asked: false } });
    expect(line?.full).toBe('Nina: De Rozenhoek, After-school. Drop-off Jelle 08:25, pick-up Mila 17:45');
  });

  it('takes the first drop-off and the last pick-up, and has no dot where the child has no such handoff', () => {
    const line = careRowLine(day([handoff('drop', '08:25', 'j', ['n']), handoff('pick', '15:00', 'j', ['n']), handoff('pick', '17:45', 'm', ['n']), handoff('drop', '13:00', 'o', ['s'])]), 'n', people, DEFAULT_AXIS, places);
    expect(line?.pick?.initial).toBe('M');
    const tim = careRowLine(day([handoff('drop', '13:00', 'o', ['s'])]), 's', people, DEFAULT_AXIS, places);
    expect(tim).toMatchObject({ words: 'At Oma’s', pick: null, drop: { initial: 'O' } });
    expect(tim?.full).toBe('Tim: At Oma’s. Drop-off Oma Rie 13:00');
  });

  it('shows nobody as "?" and an asked helper dashed, each said in words', () => {
    const none = careRowLine(day([handoff('pick', '17:45', null, ['n'], 'open')]), 'n', people, DEFAULT_AXIS, places);
    expect(none?.pick).toEqual({ initial: '?', hue: null, asked: false });
    expect(none?.full).toContain('pick-up: nobody yet');
    const asked = careRowLine(day([handoff('pick', '17:45', 'o', ['n'], 'asked')]), 'n', people, DEFAULT_AXIS, places);
    expect(asked?.pick).toEqual({ initial: 'O', hue: 'green', asked: true });
    expect(asked?.full).toContain('pick-up 17:45: asked, no answer yet');
    const askedOpen = careRowLine(day([handoff('pick', '17:45', null, ['n'], 'asked')]), 'n', people, DEFAULT_AXIS, places);
    expect(askedOpen?.pick).toEqual({ initial: '?', hue: null, asked: true });
  });

  it('has no dot on the side where the day starts or ends at home', () => {
    const home: CareDay = { date: '2026-11-09', blocks: [block('n', 'school', '08:30', '15:00', { halves: ['am'] }), block('n', 'home', '15:00', '18:00', { people: ['j'], halves: ['pm'] })], handoffs: [handoff('drop', '08:25', 'j', ['n']), handoff('pick', '15:00', 'm', ['n'])], helpers: [] };
    expect(careRowLine(home, 'n', people, DEFAULT_AXIS, places)).toMatchObject({ drop: { initial: 'J' }, pick: null });
    const early: CareDay = { ...home, blocks: [block('n', 'helper-ours', '08:30', '12:00', { people: ['o'], halves: ['am'] }), block('n', 'school', '12:00', '18:00', { halves: ['pm'] })] };
    expect(careRowLine(early, 'n', people, DEFAULT_AXIS, places)).toMatchObject({ drop: null, pick: { initial: 'M' } });
  });

  it('has no line when the child has no care that day', () => {
    expect(careRowLine(day([]), 'j', people, DEFAULT_AXIS, places)).toBeNull();
  });
});

describe('the Care row’s items of a child', () => {
  it('stacks a morning and an afternoon place, the drop-off dot on the first and the pick-up dot on the last', () => {
    const line = careRowLine(day([handoff('drop', '08:25', 'j', ['n']), handoff('pick', '17:45', 'm', ['n'])]), 'n', people, DEFAULT_AXIS, places);
    expect(line?.items).toHaveLength(2);
    expect(line?.items[0]).toMatchObject({ title: 'De Rozenhoek', part: 'Morning', drop: { initial: 'J' }, pick: null });
    expect(line?.items[1]).toMatchObject({ title: 'After-school', part: 'Afternoon', drop: null, pick: { initial: 'M' } });
  });

  it('is one item with both dots when the care is the same all day, and says Afternoon for an afternoon only', () => {
    const whole: CareDay = { date: '2026-11-09', blocks: [block('n', 'school', '08:30', '15:00', { halves: ['am', 'pm'] })], handoffs: [handoff('drop', '08:25', 'j', ['n']), handoff('pick', '15:00', 'm', ['n'])], helpers: [] };
    const one = careRowLine(whole, 'n', people, DEFAULT_AXIS, places);
    expect(one?.items).toHaveLength(1);
    expect(one?.items[0]).toMatchObject({ part: 'Full day', drop: { initial: 'J' }, pick: { initial: 'M' } });
    expect(careRowLine(day([]), 's', people, DEFAULT_AXIS, places)?.items).toMatchObject([{ title: 'At Oma’s', part: 'Afternoon' }]);
  });
});
