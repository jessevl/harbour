/**
 * @file householdApi.ts
 * @description The household and its people: read and change the household (a zone change answers the job that rebuilds what followed the old zone), change, add and remove a person, make an invitation link, and follow the `household` realtime topic so open screens refresh their people.
 * Used by: the household store and the people screens.
 */
import { pb } from './client';
import { isRecord, parseHousehold, parsePerson, str } from './parse';
import type { Hue, Household, Person, PersonRole, QuickActionChoice } from './types';

export async function getHousehold(): Promise<Household> {
  return parseHousehold(await pb.send('/api/household', { method: 'GET' }));
}

export interface HouseholdPatch {
  name?: string;
  /** An IANA zone such as Europe/Amsterdam. */
  timeZone?: string;
}

/** Admin only. A changed zone answers `zoneJob`, the job (GET /api/jobs/{id}) that rebuilds what followed the old zone. */
export async function patchHousehold(patch: HouseholdPatch): Promise<{ household: Household; zoneJob: string }> {
  const data: unknown = await pb.send('/api/household', { method: 'PATCH', body: patch });
  return { household: parseHousehold(data), zoneJob: isRecord(data) ? str(data.zoneJob) : '' };
}

export interface PersonPatch {
  name?: string;
  initial?: string;
  hue?: Hue;
  /** Admin only. A kid becomes an adult (then invited); an adult who signs in never becomes a kid; the owner stays an adult admin. */
  role?: PersonRole;
  admin?: boolean;
  /** `YYYY-MM-DD` or empty; free text. They matter for kids. */
  birthDate?: string;
  schoolGroup?: string;
  /** Only ever the person's own (an admin neither): the whole choice, or null to go back to the defaults. */
  quickActions?: QuickActionChoice | null;
}

/** Admins change anyone; a person changes their own name, initial, hue and quick actions. */
export async function patchPerson(id: string, patch: PersonPatch): Promise<Person> {
  return parsePerson(await pb.send(`/api/household/people/${encodeURIComponent(id)}`, { method: 'PATCH', body: patch }));
}

export interface NewPerson {
  name: string;
  role: PersonRole;
  /** Only for kids. */
  birthDate?: string;
  schoolGroup?: string;
  /** Only for adults. */
  admin?: boolean;
}

/** Admin only. The new person has no sign-in yet; an invitation link gives them one. */
export async function createPerson(body: NewPerson): Promise<Person> {
  return parsePerson(await pb.send('/api/household/people', { method: 'POST', body }));
}

/** Admin only. Removes the person with their calendars, address books, mail accounts, connections and devices (docs/api/household.md). */
export async function removePerson(id: string): Promise<void> {
  await pb.send(`/api/household/people/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** Admin only. Returns the link to send and when it stops working; a new link replaces the old one. */
export async function createInvitation(personId: string): Promise<{ url: string; expiresAt: string }> {
  const data: unknown = await pb.send(`/api/household/people/${encodeURIComponent(personId)}/invitation`, { method: 'POST' });
  const d = isRecord(data) ? data : {};
  return { url: str(d.url), expiresAt: str(d.expiresAt) };
}

/** Calls `onChange` with the whole household whenever it changes on the server. Returns the unsubscribe function. */
export async function subscribeHousehold(onChange: (household: Household) => void): Promise<() => Promise<void>> {
  await pb.realtime.subscribe('household', (event: unknown) => {
    if (isRecord(event) && isRecord(event.household)) onChange(parseHousehold(event.household));
  });
  return () => pb.realtime.unsubscribe('household');
}
