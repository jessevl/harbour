/**
 * @file personDraft.ts
 * @description The form value for adding a person (name, a kind of person: Admin, Member or Kid; for a kid a birth date and a group) and the pure checks and conversion around it, and the sentences for a field the server refuses, shared by the first-run screen and the People settings page.
 * Used by: NewPersonFields, the setup screen and the People settings page.
 */
import type { NewPerson, PersonRole, Role } from '@/api';

export interface PersonDraft {
  name: string;
  role: PersonRole;
  /** `YYYY-MM-DD`; only kept for a kid. */
  birthDate: string;
  /** Free text; only kept for a kid. */
  schoolGroup: string;
  /** Only kept for an adult; the People settings page offers it, first run does not. */
  admin?: boolean;
}

export const EMPTY_DRAFT: PersonDraft = { name: '', role: 'adult', birthDate: '', schoolGroup: '' };

export const ROLE_LABELS: Record<Role, string> = { adult: 'Member', kid: 'Kid', contact: 'Contact' };

/** What a person is called in the lists: Admin or Member for an adult (who signs in), Kid for a kid (a profile that never signs in). */
export function roleLabel(role: Role, admin: boolean): string {
  return role === 'adult' && admin ? 'Admin' : ROLE_LABELS[role];
}

/** The three kinds of person an admin picks from: an adult is an Admin or a Member, a kid is a profile that never signs in. */
export type PersonKind = 'admin' | 'member' | 'kid';

export const KIND_LABELS: Record<PersonKind, string> = { admin: 'Admin', member: 'Member', kid: 'Kid' };

export function kindOf(role: PersonRole, admin: boolean): PersonKind {
  return role === 'kid' ? 'kid' : admin ? 'admin' : 'member';
}

/** The role and admin flag a kind of person stands for. */
export function roleOfKind(kind: PersonKind): { role: PersonRole; admin: boolean } {
  return kind === 'kid' ? { role: 'kid', admin: false } : { role: 'adult', admin: kind === 'admin' };
}

const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** A calendar date in `YYYY-MM-DD` form that exists (no 2017-02-31). */
function isRealDate(value: string): boolean {
  if (!DATE.test(value)) return false;
  const date = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === value;
}

/** What is wrong with a draft, in words, or null when it can be sent. A birth date is optional. */
export function draftProblem(draft: PersonDraft): string | null {
  if (draft.name.trim() === '') return 'Give the person a name';
  if (draft.role === 'kid' && draft.birthDate !== '' && !isRealDate(draft.birthDate)) return 'The birth date needs to be a real date';
  return null;
}

/** The request body for a draft: the birth date and group only go along for a kid, admin only for an adult. */
export function draftToPerson(draft: PersonDraft): NewPerson {
  const person: NewPerson = { name: draft.name.trim(), role: draft.role };
  if (draft.role === 'adult' && draft.admin === true) person.admin = true;
  if (draft.role === 'kid') {
    if (draft.birthDate !== '') person.birthDate = draft.birthDate;
    if (draft.schoolGroup.trim() !== '') person.schoolGroup = draft.schoolGroup.trim();
  }
  return person;
}

/** What a refused field of a person means, by the server's name (the forms mark the name and the group; the role and the birth date come from lists). */
export const PERSON_FIELDS: Readonly<Record<string, string>> = {
  name: 'Enter a name of up to 100 characters.',
  schoolGroup: 'Keep the group under 100 characters.',
};
