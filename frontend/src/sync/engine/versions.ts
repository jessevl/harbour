/**
 * @file versions.ts
 * @description Echo handling by version. The device remembers the newest `modseq` and `ruleEpoch` of each collection it has taken in (from a fetched window or a write's refetch). A realtime message that is not newer than that is this device's own echo or a duplicate and is ignored; a newer one, or a rule change, is a change by someone else and refetches the windows. Writes hold the collection's lock while they send and refetch, so the message our own write caused waits until the version is known.
 *
 * Used by: the realtime manager and the window cache.
 */
import type { CalendarMessage } from '@/api/calendarApi';

const known = new Map<string, { modseq: number; ruleEpoch: number }>();

/** Remembers that the device has taken in the collection at this version. */
export function noteCollectionVersion(collection: string, modseq: number, ruleEpoch: number): void {
  const before = known.get(collection);
  if (!before || ruleEpoch > before.ruleEpoch || (ruleEpoch === before.ruleEpoch && modseq > before.modseq)) known.set(collection, { modseq, ruleEpoch });
}

/** True when a message carries nothing new to this device. */
export function isKnownMessage(message: CalendarMessage): boolean {
  const have = known.get(message.collection);
  if (!have) return false;
  if (message.rules === true) return (message.ruleEpoch ?? 0) <= have.ruleEpoch;
  if (message.modseq === undefined) return false;
  return message.modseq <= have.modseq && (message.ruleEpoch ?? have.ruleEpoch) <= have.ruleEpoch;
}

/** Forgets everything (sign-out, tests). */
export function resetVersions(): void {
  known.clear();
}
