/**
 * @file handoffEvent.test.ts
 * @description The handoff event's words: adults then helpers, the asked state from the care day's legs, and the note outside a place's hours (none inside them, none for a group's own row).
 */
import { describe, expect, it } from 'vitest';
import type { CareDay, CarePlace, Handoff } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { handoffPeople, hoursNote, isAsked } from './handoffEvent';

const person = (id: string, role: Person['role']): Person => ({ id, name: id, initial: id[0] ?? '', hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '' }) as Person;

const berkhof = {
  name: 'De Berkhof',
  hours: [
    { weekdays: [1, 2, 3, 4, 5], from: '08:00', to: '18:00' },
    { weekdays: [5], group: 'group 3', from: '08:30', to: '12:15' },
  ],
} as CarePlace;

const handoff = (legs: string[], state: Handoff['state']): Handoff => ({ legs, time: '17:45', kind: 'pick', by: 'j', children: ['n'], at: [], where: '', event: null, state, doneAt: null, doneBy: null });

describe('handoff event', () => {
  it('lists adults, then helpers, and no kids', () => {
    expect(handoffPeople([person('n', 'kid'), person('o', 'contact'), person('j', 'adult')]).map((p) => p.id)).toEqual(['j', 'o']);
  });

  it('says asked while a helper has not answered for its legs', () => {
    const day = { date: '2026-11-19', blocks: [], helpers: [], handoffs: [handoff(['r:a:2026-11-19:pick'], 'asked')] } as CareDay;
    expect(isAsked(day, ['r:a:2026-11-19:pick', 'r:b:2026-11-19:pick'])).toBe(true);
    expect(isAsked(day, ['r:c:2026-11-19:pick'])).toBe(false);
    expect(isAsked(undefined, ['r:a:2026-11-19:pick'])).toBe(false);
  });

  it('notes a time outside the hours, and nothing inside them', () => {
    expect(hoursNote(berkhof, '2026-11-16', 17 * 60 + 45, 18 * 60)).toBeNull();
    expect(hoursNote(berkhof, '2026-11-16', 18 * 60, 18 * 60 + 15)).toBe('De Berkhof is open 08:00–18:00 on Mondays.');
    expect(hoursNote(berkhof, '2026-11-15', 9 * 60, 9 * 60 + 15)).toBeNull();
    expect(hoursNote(undefined, '2026-11-16', 0, 15)).toBeNull();
  });
});
