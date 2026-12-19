/**
 * @file parse.test.ts
 * @description Tests that the API parsers keep what the server sent, fall back for what is missing or of the wrong type, and never accept coral as a hue.
 */
import { describe, expect, it } from 'vitest';
import { parseHousehold, parsePerson } from './parse';

describe('parsePerson', () => {
  it('reads the shape of docs/api/household.md', () => {
    const person = parsePerson({ id: 'u1', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'jelle@example.org', hasSignIn: true, birthDate: '', schoolGroup: '' });
    expect(person).toEqual({ id: 'u1', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'jelle@example.org', hasSignIn: true, birthDate: '', schoolGroup: '' });
  });

  it('derives the initial and falls back for odd values', () => {
    const person = parsePerson({ id: 'u2', name: 'mila', hue: 'coral', role: 'wizard', admin: 'yes' });
    expect(person.initial).toBe('M');
    expect(person.hue).toBe('gray');
    expect(person.role).toBe('adult');
    expect(person.admin).toBe(false);
    expect(person.owner).toBeUndefined();
  });

  it('marks the owner', () => {
    expect(parsePerson({ id: 'u1', name: 'Jelle', admin: true, owner: true }).owner).toBe(true);
  });
});

describe('a person\'s quick actions', () => {
  it('are left out until the person has chosen (the defaults then)', () => {
    expect(parsePerson({ id: 'u1', name: 'Jelle' }).quickActions).toBeUndefined();
    expect(parsePerson({ id: 'u1', name: 'Jelle', quickActions: null }).quickActions).toBeUndefined();
  });
  it('keep a choice, dropping unknown ids and repeats, four on hover at most', () => {
    const person = parsePerson({ id: 'u1', name: 'Jelle', quickActions: { hover: ['star', 'launch', 'star', 'archive', 'read', 'snooze', 'delete'], swipeRight: 'delete', swipeLeft: null } });
    expect(person.quickActions).toEqual({ hover: ['star', 'archive', 'read', 'snooze'], swipeRight: 'delete', swipeLeft: null });
    expect(parsePerson({ id: 'u1', name: 'J', quickActions: { hover: 'archive', swipeLeft: 'launch' } }).quickActions).toEqual({ hover: [], swipeRight: null, swipeLeft: null });
  });
});

describe('parseHousehold', () => {
  it('parses the people and survives a missing list', () => {
    expect(parseHousehold({ id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [{ id: 'u1', name: 'A' }] }).people).toHaveLength(1);
    expect(parseHousehold(null).people).toEqual([]);
  });

  it('reads the first day of the week, Monday unless it says Sunday', () => {
    expect(parseHousehold({ weekStart: 'sunday' }).weekStart).toBe('sunday');
    expect(parseHousehold({ weekStart: 'saturday' }).weekStart).toBe('monday');
    expect(parseHousehold({}).weekStart).toBe('monday');
  });
});
