/**
 * @file personChange.test.ts
 * @description Tests the words of the role, admin, removal and zone questions.
 */
import { describe, expect, it } from 'vitest';
import type { Person } from '@/api';
import { removalWords, roleChangeWords, ZONE_CHANGE_WORDS } from './personChange';

const person = (over: Partial<Person>): Person => ({ id: 'p1', name: 'Mila', initial: 'M', hue: 'orange', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', ...over });

describe('roleChangeWords', () => {
  it('says nothing when nothing changes', () => {
    expect(roleChangeWords(person({}), 'adult', false)).toEqual([]);
  });
  it('says an admin who becomes a kid loses admin rights and mail', () => {
    const words = roleChangeWords(person({ admin: true }), 'kid', true);
    expect(words.some((w) => w.includes('never signs in'))).toBe(true);
    expect(words.some((w) => w.includes('can no longer change the household'))).toBe(true);
  });
  it('says a kid who becomes an adult can be invited', () => {
    const words = roleChangeWords(person({ name: 'Pip', role: 'kid', hasSignIn: false }), 'adult', false);
    expect(words[0]).toContain('can be invited to sign in');
  });
  it('says what making an admin does', () => {
    expect(roleChangeWords(person({}), 'adult', true)).toEqual(['Mila can change the household, its people and its time zone.']);
  });
});

describe('removalWords', () => {
  it('names mail and connections for an adult', () => {
    const words = removalWords(person({}));
    expect(words[0]).toBe("Mila's own calendars and address book are deleted, with their events and cards.");
    expect(words.some((w) => w.startsWith('Their mail accounts'))).toBe(true);
    expect(words.at(-1)).toBe('This cannot be undone.');
  });
  it('names care for a kid without a sign-in', () => {
    const words = removalWords(person({ name: 'Pip', role: 'kid', hasSignIn: false }));
    expect(words[0]).toBe("Pip's own calendars are deleted, with their events.");
    expect(words.some((w) => w.includes('care'))).toBe(true);
    expect(words.some((w) => w.includes('signed out'))).toBe(false);
    expect(words.some((w) => w.includes('mail'))).toBe(false);
  });
});

describe('ZONE_CHANGE_WORDS', () => {
  it('starts with what follows the zone', () => {
    expect(ZONE_CHANGE_WORDS[0]).toContain('Events without a time zone and dinners follow the new zone');
  });
});
