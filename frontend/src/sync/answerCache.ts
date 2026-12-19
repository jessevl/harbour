/**
 * @file answerCache.ts
 * @description The device's copy of a few screens' last answers (the household, the server config, the address books): one Dexie table, `answers`, keyed by name, with the answer's version, its body and when it was fetched. At most 200 entries; the oldest are dropped first. A screen reads it before the network and replaces it when the network answers. Mail never goes here: the provider is the truth for mail.
 * Used by: the household, config and contacts stores, and the sign-out that clears it.
 */
import { offlineDb } from './offlineDb';

/** How many answers stay on the device. */
export const MAX_ANSWERS = 200;

export interface CachedAnswer<T> {
  version: string;
  body: T;
  fetchedAt: number;
}

/** The kept answer for a key, or undefined (also when IndexedDB cannot be read). */
export async function getAnswer<T>(key: string): Promise<CachedAnswer<T> | undefined> {
  try {
    const record = await offlineDb.answers.get(key);
    return record ? { version: record.version, body: record.body as T, fetchedAt: record.fetchedAt } : undefined;
  } catch {
    return undefined;
  }
}

/** Keeps an answer, replacing the one under the key, and drops the oldest beyond the cap. Never throws: a device without storage just starts from the network. */
export async function putAnswer(key: string, body: unknown, version = ''): Promise<void> {
  try {
    await offlineDb.answers.put({ key, version, body, fetchedAt: Date.now() });
    const count = await offlineDb.answers.count();
    if (count > MAX_ANSWERS) {
      const oldest = await offlineDb.answers.orderBy('fetchedAt').limit(count - MAX_ANSWERS).primaryKeys();
      await offlineDb.answers.bulkDelete(oldest);
    }
  } catch {
    // The copy is a convenience.
  }
}

/** Forgets every kept answer (sign-out). */
export async function clearAnswers(): Promise<void> {
  try {
    await offlineDb.answers.clear();
  } catch {
    // Nothing to forget.
  }
}
