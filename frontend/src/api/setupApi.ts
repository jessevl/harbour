/**
 * @file setupApi.ts
 * @description First run: `GET /api/config` (version, server name, whether setup is needed, whether this is the fake household, the DAV and server addresses, the contact) and `POST /api/setup`, which creates the household and the admin and answers with a sign-in.
 * Used by: the auth store and the setup screen.
 */
import { pb } from './client';
import { isRecord, parseHousehold, str } from './parse';
import type { Household, PersonRole } from './types';

export interface AppConfig {
  version: string;
  serverName: string;
  needsSetup: boolean;
  fake: boolean;
  /** Where CalDAV and CardDAV are, when the server says (its public address); empty falls back to this page's own origin. */
  davUrl: string;
  /** The server address as set (HARBOUR_PUBLIC_URL, else the household's own); empty when none is. */
  publicUrl: string;
  /** How to reach the person who runs the server (HARBOUR_CONTACT); empty when not set. */
  contact: string;
}

export async function getConfig(): Promise<AppConfig> {
  const data: unknown = await pb.send('/api/config', { method: 'GET' });
  const d = isRecord(data) ? data : {};
  return { version: str(d.version), serverName: str(d.serverName), needsSetup: d.needsSetup === true, fake: d.fake === true, davUrl: str(d.davUrl), publicUrl: str(d.publicUrl), contact: str(d.contact) };
}

export interface SetupBody {
  household: { name: string; timeZone: string };
  admin: { name: string; email: string; password: string };
  people: Array<{ name: string; role: PersonRole; birthDate?: string; schoolGroup?: string }>;
}

/** Stores the sign-in of an auth response (`{ token, record }`) so the app is signed in at once. */
export function saveAuthResponse(data: unknown): void {
  const d = isRecord(data) ? data : {};
  const record = isRecord(d.record) ? d.record : null;
  if (typeof d.token !== 'string' || record === null) throw new Error('The server did not sign you in');
  // The id and the collection are the two fields PocketBase's store needs.
  pb.authStore.save(d.token, { ...record, id: str(record.id), collectionId: str(record.collectionId), collectionName: str(record.collectionName, 'users') });
}

/** Creates the household and signs the admin in (the token is stored). */
export async function postSetup(body: SetupBody, secret = ''): Promise<Household> {
  // The one-time secret the server printed when it started (a standalone first run); Yard's flow never reaches this screen.
  const headers = secret.trim() === '' ? undefined : { 'X-Setup-Token': secret.trim() };
  const data: unknown = await pb.send('/api/setup', { method: 'POST', body, headers });
  saveAuthResponse(data);
  return parseHousehold(isRecord(data) ? data.household : null);
}
