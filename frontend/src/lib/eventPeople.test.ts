/**
 * @file eventPeople.test.ts
 * @description The colour rule of a new event, the people shown as dots, the words for them, and whom For offers (the same in the menu and the panels).
 */
import { describe, expect, it } from 'vitest';
import type { Person } from '@/api/types';
import { dotPeople, eventHue, eventLanes, forChoices, forWords } from './eventPeople';

const person = (id: string, hue: Person['hue']): Person => ({ id, name: id, initial: id.slice(0, 1).toUpperCase(), hue, role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const tim = person('tim', 'green');
const jelle = person('jelle', 'blue');
const nina = person('nina', 'pink');
const people = [jelle, tim, nina];
const family = { owner: '', hue: 'orange' as const };
const mine = { owner: 'jelle', hue: 'blue' as const };

describe('eventHue', () => {
  it('takes the colour of exactly one person', () => {
    expect(eventHue(['tim'], people, family)).toBe('green');
    expect(eventHue(['tim'], people, mine)).toBe('green');
  });
  it('is gray for two or more people', () => {
    expect(eventHue(['tim', 'jelle'], people, family)).toBe('gray');
    expect(eventHue(['tim', 'jelle', 'nina'], people, mine)).toBe('gray');
  });
  it('is the calendar colour for nobody, gray on a Family calendar', () => {
    expect(eventHue([], people, mine)).toBe('blue');
    expect(eventHue([], people, family)).toBe('gray');
  });
  it('falls back to the calendar when the one person is not known', () => {
    expect(eventHue(['ghost'], people, mine)).toBe('blue');
  });
});

describe('dotPeople', () => {
  it('lists every person of an event for several, in the order named, with no cap', () => {
    expect(dotPeople({ for: ['nina', 'tim', 'jelle'] }, people).map((p) => p.id)).toEqual(['nina', 'tim', 'jelle']);
    const many = Array.from({ length: 9 }, (_, i) => person(`p${i}`, 'blue'));
    expect(dotPeople({ for: many.map((p) => p.id) }, many)).toHaveLength(9);
  });
  it('shows nothing for one person or nobody', () => {
    expect(dotPeople({ for: ['tim'] }, people)).toEqual([]);
    expect(dotPeople({ for: [] }, people)).toEqual([]);
  });
});

describe('forWords', () => {
  it('reads as a list', () => {
    expect(forWords([])).toBe('');
    expect(forWords(['Tim'])).toBe('for Tim');
    expect(forWords(['Tim', 'Jelle'])).toBe('for Tim and Jelle');
    expect(forWords(['Tim', 'Jelle', 'Nina'])).toBe('for Tim, Jelle and Nina');
  });
});

describe('eventLanes', () => {
  it('is the people named, else the owner of a personal calendar, else everyone', () => {
    expect(eventLanes(['tim', 'nina'], people, family)).toEqual(['tim', 'nina']);
    expect(eventLanes([], people, mine)).toEqual(['jelle']);
    expect(eventLanes([], people, family)).toEqual(['jelle', 'tim', 'nina']);
  });
});

describe('forChoices', () => {
  it('offers the adults and kids, and a contact only when the event is already for them', () => {
    const oma: Person = { ...jelle, id: 'o', name: 'Oma', role: 'contact' };
    const all = [jelle, oma, tim, nina];
    expect(forChoices(all, []).map((p) => p.id)).toEqual([jelle.id, tim.id, nina.id]);
    expect(forChoices(all, ['o']).map((p) => p.id)).toEqual([jelle.id, 'o', tim.id, nina.id]);
  });
});
