/**
 * @file onboardingApi.ts
 * @description What onboarding needs beyond the connect endpoints: the person's saved progress (`PUT /api/me/onboarding`, read back from their auth record's preferences: fresh with `loadOnboarding`, or as the record held since the sign-in with `heldOnboarding`) and the address lookup of `POST /api/mail/discover` with the `dav` answer (a CalDAV and CardDAV server found for the address), told apart into found, Gmail ("comes later"), nothing found and not an address.
 * Used by: the onboarding flow, the onboarding store and the sign-in form.
 */
import { ClientResponseError } from 'pocketbase';
import { pb } from './client';
import { isRecord, str } from './parse';

export type OnboardingStatus = 'in-progress' | 'later' | 'done';

export interface OnboardingProgress {
  step: string;
  status: OnboardingStatus;
  choices: Record<string, unknown>;
}

function parseProgress(data: unknown): OnboardingProgress | null {
  if (!isRecord(data) || typeof data.step !== 'string') return null;
  const status = data.status === 'later' || data.status === 'done' ? data.status : 'in-progress';
  return { step: data.step, status, choices: isRecord(data.choices) ? data.choices : {} };
}

function progressOfRecord(record: unknown): OnboardingProgress | null {
  const preferences: unknown = isRecord(record) ? record.preferences : null;
  return isRecord(preferences) ? parseProgress(preferences.onboarding) : null;
}

/** The signed-in person's saved progress, or null when they have none (read from a fresh auth record, so another device's progress shows). */
export async function loadOnboarding(): Promise<OnboardingProgress | null> {
  const auth = await pb.collection('users').authRefresh();
  return progressOfRecord(auth.record);
}

/** The progress in the auth record this device holds for `personId` (as the sign-in or the start's refresh brought it), or null; no request. */
export function heldOnboarding(personId: string): OnboardingProgress | null {
  const record = pb.authStore.record;
  return record && record.id === personId ? progressOfRecord(record) : null;
}

export async function saveOnboarding(progress: OnboardingProgress): Promise<void> {
  await pb.send('/api/me/onboarding', { method: 'PUT', body: progress });
}

/** What discovery found for an address that matters to onboarding. */
export interface FoundAddress {
  address: string;
  /** The provider's name when it is a known one ("fastmail"), else empty. */
  provider: string;
  /** A CalDAV and a CardDAV server were found (addresses), or empty. */
  caldav: string;
  carddav: string;
}

export type AddressLookup =
  | { kind: 'found'; found: FoundAddress }
  | { kind: 'gmail'; message: string }
  | { kind: 'none' }
  | { kind: 'invalid' };

/** Looks an address up. Any other failure (the server is away, too many tries) throws. */
export async function lookUpAddress(address: string): Promise<AddressLookup> {
  try {
    const data: unknown = await pb.send('/api/mail/discover', { method: 'POST', body: { address } });
    const d = isRecord(data) ? data : {};
    const dav = isRecord(d.dav) ? d.dav : {};
    return { kind: 'found', found: { address: str(d.address, address), provider: str(d.provider), caldav: str(dav.caldav), carddav: str(dav.carddav) } };
  } catch (error) {
    if (error instanceof ClientResponseError) {
      if (error.status === 422) return { kind: 'gmail', message: str(error.response.message, 'Gmail comes later. Google calendars and contacts can be connected now.') };
      if (error.status === 404) return { kind: 'none' };
      if (error.status === 400) return { kind: 'invalid' };
    }
    throw error;
  }
}
