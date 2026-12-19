/**
 * @file careContacts.test.ts
 * @description The people the care screens make of the Family-book contacts that hold care: the person, the household with them after its own people, the words for a contact with no address, and the id a card is named by.
 */
import { describe, expect, it } from 'vitest';
import type { Household } from '@/api/types';
import { canMail, careContactPerson, careIdOfCard, notMailedWords, withCarers } from './careContacts';

const household: Household = {
  id: 'h',
  name: 'Home',
  timeZone: 'Europe/Amsterdam',
  people: [{ id: 'jelle', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'j@x.test', hasSignIn: true, birthDate: '', schoolGroup: '' }],
};

describe('care contacts', () => {
  it('makes a person with no sign-in of a card that holds care', () => {
    const oma = careContactPerson({ id: '5f0b6c1e-0000-4000-8000-00000000c007', name: 'Oma Rie', email: 'oma@x.test' });
    expect(oma).toMatchObject({ id: '5f0b6c1e-0000-4000-8000-00000000c007', name: 'Oma Rie', initial: 'O', role: 'contact', hasSignIn: false, admin: false, email: 'oma@x.test' });
  });

  it('puts the contacts after the household’s own people, and replaces the ones it had', () => {
    const once = withCarers(household, [{ id: 'a', name: 'Oma', email: '' }]);
    expect(once.people.map((p) => p.id)).toEqual(['jelle', 'a']);
    const twice = withCarers(once, [{ id: 'b', name: 'Opa', email: '' }]);
    expect(twice.people.map((p) => p.id)).toEqual(['jelle', 'b']);
  });

  it('says a contact with no address is not mailed, and nobody else is', () => {
    const none = careContactPerson({ id: 'a', name: 'Eva', email: '' });
    expect(canMail(none)).toBe(false);
    expect(notMailedWords(none)).toMatch(/Eva has no e-mail address in the Family book, so Harbour cannot mail them/);
    expect(notMailedWords(careContactPerson({ id: 'b', name: 'Oma', email: 'o@x.test' }))).toBeNull();
    expect(notMailedWords(household.people[0] as never)).toBeNull();
  });

  it('names a card by its bare lower-case UID', () => {
    expect(careIdOfCard('urn:uuid:5F0B6C1E-0000-4000-8000-00000000C007')).toBe('5f0b6c1e-0000-4000-8000-00000000c007');
    expect(careIdOfCard('5f0b6c1e-0000-4000-8000-00000000c007')).toBe('5f0b6c1e-0000-4000-8000-00000000c007');
  });
});
