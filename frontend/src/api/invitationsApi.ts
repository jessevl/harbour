/**
 * @file invitationsApi.ts
 * @description The invitation link: look up who is invited, and accept with an e-mail address and a password, which signs the person in.
 * Used by: the invitation screen.
 */
import { pb } from './client';
import { isRecord, parsePerson, str } from './parse';
import { saveAuthResponse } from './setupApi';
import type { Hue } from './types';

export interface InvitationInfo {
  person: { name: string; initial: string; hue: Hue };
  householdName: string;
  invitedBy: string;
}

/** The invitation behind a link. Rejects with a 404 for a token that is unknown, used or expired. */
export async function getInvitation(token: string): Promise<InvitationInfo> {
  const data: unknown = await pb.send(`/api/invitations/${encodeURIComponent(token)}`, { method: 'GET' });
  const d = isRecord(data) ? data : {};
  const person = parsePerson(d.person);
  return {
    person: { name: person.name, initial: person.initial, hue: person.hue },
    householdName: isRecord(d.household) ? str(d.household.name) : '',
    invitedBy: isRecord(d.invitedBy) ? str(d.invitedBy.name) : '',
  };
}

/** Sets the person's e-mail and password and signs them in (the token is stored). */
export async function acceptInvitation(token: string, email: string, password: string): Promise<void> {
  saveAuthResponse(await pb.send(`/api/invitations/${encodeURIComponent(token)}/accept`, { method: 'POST', body: { email, password } }));
}

export interface ClaimInfo {
  name: string;
  email: string;
  householdName: string;
  /** True under Yard: nobody has a password there, so the link only opens Harbour and asks for none. */
  managed: boolean;
}

/** The setup claim behind a link from Yard. Rejects with a 404 for a link that is unknown, used or expired. */
export async function getClaim(token: string): Promise<ClaimInfo> {
  const data: unknown = await pb.send(`/api/claim/${encodeURIComponent(token)}`, { method: 'GET' });
  const d = isRecord(data) ? data : {};
  return {
    name: isRecord(d.person) ? str(d.person.name) : '',
    email: isRecord(d.person) ? str(d.person.email) : '',
    householdName: isRecord(d.household) ? str(d.household.name) : '',
    managed: d.managed === true,
  };
}

/** Sets the first admin's password (none under Yard: leave it out) and signs them in (the token is stored). */
export async function acceptClaim(token: string, password?: string): Promise<void> {
  saveAuthResponse(await pb.send(`/api/claim/${encodeURIComponent(token)}/accept`, { method: 'POST', body: password === undefined ? {} : { password } }));
}
