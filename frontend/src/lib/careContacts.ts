/**
 * @file careContacts.ts
 * @description A contact that holds care is a card of the Family book, named in the care plan by its UID. It has no account and never signs in; Harbour mails it the asks and check-ins. The app writes such a contact as a person with the role `contact` (no sign-in, a grey avatar) so the care screens name it like anyone, and these pure functions make that person, join the contacts to the household's people and say whether Harbour can mail one.
 * Used by: the household store, the contact picker and the care screens.
 */
import type { CareContact } from '@/api/careApi';
import type { Household, Person } from '@/api/types';

/** The person the care screens use for a contact: no sign-in, grey, the first letter as its initial. */
export function careContactPerson(contact: CareContact): Person {
  const name = contact.name.trim() || 'Contact';
  return { id: contact.id, name, initial: name.slice(0, 1).toUpperCase(), hue: 'gray', role: 'contact', admin: false, email: contact.email, hasSignIn: false, birthDate: '', schoolGroup: '' };
}

/** The household with the contacts that hold care after its own people. */
export function withCarers(household: Household, contacts: readonly CareContact[]): Household {
  const own = household.people.filter((p) => p.role !== 'contact');
  return { ...household, people: [...own, ...contacts.map(careContactPerson)] };
}

/** Whether Harbour can mail the contact: its card has an e-mail address. A contact without one is simply not mailed. */
export function canMail(person: Person): boolean {
  return person.role !== 'contact' || person.email !== '';
}

/** The words that say a contact is not mailed, or null when it is (or is no contact). */
export function notMailedWords(person: Person): string | null {
  return canMail(person) ? null : `${person.name} has no e-mail address in the Family book, so Harbour cannot mail them. Add one to their card, or ask them yourself.`;
}

/** The id a Family-book card is named by in the care plan: its UID without the `urn:uuid:` prefix, in lower case. */
export function careIdOfCard(uid: string): string {
  return uid.trim().toLowerCase().replace(/^urn:uuid:/, '');
}
