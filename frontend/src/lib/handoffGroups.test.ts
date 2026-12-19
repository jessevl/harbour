/**
 * @file handoffGroups.test.ts
 * @description Handoffs that overlap in a day become one group with a combined label and the people's names; a lone handoff, separate handoffs and normal events stay as they are.
 */
import { describe, expect, it } from 'vitest';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { groupHandoffs } from './handoffGroups';

const person = (id: string, name: string) => ({ id, name, initial: name[0], hue: 'blue', role: 'kid' }) as unknown as Person;
const people = [person('p', 'Pip'), person('n', 'Nina'), person('s', 'Tim')];
const at = (key: string, summary: string, from: string, to: string, extra: Partial<Instance> = {}) =>
  ({ key, summary, start: `2026-11-10T${from}:00+01:00`, end: `2026-11-10T${to}:00+01:00`, for: [], allDay: false, ...extra }) as unknown as Instance;

describe('groupHandoffs', () => {
  it('names the children the plan says, not the people who do the handoff', () => {
    const a = at('a', 'Drop off Pip', '08:25', '08:35', { handoff: 'drop', for: ['n'], plan: { children: ['p'] } });
    const b = at('b', 'Drop off Nina and Tim', '08:30', '08:40', { handoff: 'drop', for: ['n'], plan: { children: ['n', 's'] } });
    const { groups } = groupHandoffs([a, b], '2026-11-10', people);
    expect(groups[0]?.names).toEqual(['Pip', 'Nina', 'Tim']);
    expect(groups[0]?.people.map((p) => p.id)).toEqual(['p', 'n', 's']);
  });

  it('combines overlapping drop-offs into one labelled group, in order of the people named', () => {
    const a = at('a', 'Drop off Pip', '08:25', '08:35', { handoff: 'drop', for: ['p'] });
    const b = at('b', 'Drop off Nina and Tim', '08:30', '08:40', { handoff: 'drop', for: ['n', 's'] });
    const meeting = at('m', 'Standup', '08:30', '09:00');
    const { rest, groups } = groupHandoffs([a, b, meeting], '2026-11-10', people);
    expect(rest).toEqual([meeting]);
    expect(groups).toHaveLength(1);
    expect(groups[0]?.stand.summary).toBe('Drop-offs · Pip, Nina, Tim');
    expect(groups[0]?.members).toEqual([a, b]);
    expect(groups[0]?.stand.start).toBe(a.start);
    // The chip is at least 40 minutes tall so a narrow column can read two lines of it.
    expect(groups[0]?.stand.end).toBe('2026-11-10T09:05:00+01:00');
  });

  it('reads names from the titles when nobody is named, and calls a mix Handoffs', () => {
    const a = at('a', 'Drop off Pip', '08:00', '08:30', { handoff: 'drop' });
    const b = at('b', 'Pick up Nina and Tim', '08:10', '08:40', { handoff: 'pick' });
    const { groups } = groupHandoffs([a, b], '2026-11-10', []);
    expect(groups[0]?.stand.summary).toBe('Handoffs · Pip, Nina, Tim');
  });

  it('leaves a lone handoff and separate ones alone', () => {
    const a = at('a', 'Drop off Pip', '08:00', '08:10', { handoff: 'drop' });
    const b = at('b', 'Pick up Pip', '15:00', '15:10', { handoff: 'pick' });
    const { rest, groups } = groupHandoffs([a, b], '2026-11-10', people);
    expect(groups).toEqual([]);
    expect(rest).toEqual([a, b]);
  });
});
