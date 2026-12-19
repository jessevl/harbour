/**
 * @file householdStore.test.ts
 * @description Tests the household selectors: finding a person, the admins, who can still be invited, and the first day of the week (Monday unless the household says Sunday).
 */
import { describe, expect, it } from 'vitest';
import type { Household, Person } from '@/api';
import { selectAdmins, selectFirstDay, selectInvitable, selectPeople, selectPerson } from './householdStore';

function person(id: string, over: Partial<Person> = {}): Person {
  return { id, name: id, initial: id.charAt(0).toUpperCase(), hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '', ...over };
}

const household: Household = {
  id: 'h',
  name: 'Home',
  timeZone: 'Europe/Amsterdam',
  people: [person('jelle', { admin: true, hasSignIn: true }), person('mila', { hasSignIn: true }), person('nina', { role: 'kid' })],
};

describe('household selectors', () => {
  it('finds a person by id, and nobody without a household or an id', () => {
    expect(selectPerson(household, 'mila')?.name).toBe('mila');
    expect(selectPerson(household, 'nobody')).toBeUndefined();
    expect(selectPerson(null, 'mila')).toBeUndefined();
    expect(selectPerson(household, null)).toBeUndefined();
  });

  it('lists the admins and the people without a sign-in', () => {
    expect(selectAdmins(household).map((p) => p.id)).toEqual(['jelle']);
    expect(selectInvitable(household).map((p) => p.id)).toEqual([]); // the kid never signs in
    expect(selectInvitable(null)).toEqual([]);
  });

  it('gives the same empty list every time before the household loads, so a store subscription settles', () => {
    expect(selectPeople({ household: null })).toBe(selectPeople({ household: null }));
    expect(selectPeople({ household })).toBe(household.people);
  });

  describe('the first day of the week', () => {
    it('is Monday unless the household says Sunday', () => {
      expect(selectFirstDay({ household })).toBe(1);
      expect(selectFirstDay({ household: { ...household, weekStart: 'sunday' } })).toBe(0);
    });
  });
});
