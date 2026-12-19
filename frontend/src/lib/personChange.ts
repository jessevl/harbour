/**
 * @file personChange.ts
 * @description What changing a person's role or admin rights, removing a person, and changing the household's time zone do, in words for the question Settings asks first (docs/api/household.md). Pure, with tests.
 * Used by: the People settings page (PersonEditor, HouseholdNameZone).
 */
import type { Person, PersonRole } from '@/api';

/** The lines that say what a role or admin change does; empty when nothing changes. */
export function roleChangeWords(person: Person, role: PersonRole, admin: boolean): string[] {
  const name = person.name;
  const lines: string[] = [];
  const nextAdmin = role === 'adult' && admin;
  if (person.role !== role) {
    if (role === 'adult') lines.push(`${name} can be invited to sign in, and then has mail, connected accounts and an address book of their own.`);
    if (role === 'kid') lines.push(`${name} becomes a profile that never signs in, with no mail.`);
    lines.push('What everyone sees of the calendars is worked out again, and phones fetch them again.');
  }
  if (person.admin && !nextAdmin) lines.push(`${name} can no longer change the household, its people or its time zone.`);
  if (!person.admin && nextAdmin) lines.push(`${name} can change the household, its people and its time zone.`);
  return lines;
}

/** The lines that say what removing a person does. */
export function removalWords(person: Person): string[] {
  const name = person.name;
  const lines = [`${name}'s own calendars${person.role === 'adult' ? ' and address book are' : ' are'} deleted, with their events${person.role === 'adult' ? ' and cards' : ''}.`];
  if (person.role === 'adult') {
    lines.push('Their mail accounts are removed from Harbour; the mail stays at the provider.');
    lines.push('Their connected accounts are disconnected; what Harbour copied from them goes, and the provider keeps its own.');
  }
  if (person.role === 'kid') lines.push(`${name}'s care (the usual week and swaps) is deleted.`);
  lines.push(`Their drop-offs and pick-ups from today on become “Who?”, and Family events for ${name} move to Everyone.`);
  if (person.hasSignIn) lines.push(`${name} is signed out everywhere, and their device passwords and notifications end.`);
  lines.push('This cannot be undone.');
  return lines;
}

/** The lines that say what a change of the household's time zone moves. */
export const ZONE_CHANGE_WORDS: readonly string[] = [
  'Events without a time zone and dinners follow the new zone: 18:00 stays 18:00.',
  'Drop-offs and pick-ups of the care plan move to the new zone at the same times.',
  'Events with a time zone of their own (most events made on a phone or from an invitation) keep their time, shown in the new zone.',
  'Days, term time, reminders and the work-day window of connected calendars follow the new zone.',
];
