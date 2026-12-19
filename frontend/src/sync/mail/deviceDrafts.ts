/**
 * @file deviceDrafts.ts
 * @description The open draft's unsaved state on this device (compose.md, "Saving in the web app"): one sealed record per draft, written a moment after each change and removed once the server has acknowledged that exact version. It holds the six editable fields, the server version they were made from and the merge base, so a reload or a crash brings the text back and the usual field-by-field merge can run against whatever the server holds by then. Sealed like all mail on the device (deviceMail.ts: AES-GCM, a non-extractable key), tied to the person through the device owner (deviceOwner.ts empties the table at sign-out and for another person) and emptied with the rest of the device's mail. Every function swallows storage and crypto failures: a device that cannot keep it keeps nothing, and saving to the server works as before.
 * Used by: the compose saver (stores/composeSave.ts) and the draft recovery at start (stores/draftRecovery.ts).
 */
import type { DraftFields, MergeBase } from '@/lib/draftMerge';
import { offlineDb } from '../offlineDb';
import { open, seal } from './deviceMail';

/** What is kept of an open draft. */
export interface LocalDraft {
  fields: DraftFields;
  /** The server version `fields` were made from. */
  version: number;
  base: MergeBase;
}

/** Keeps (replaces) the unsaved state of a draft. */
export async function keepLocalDraft(id: string, local: LocalDraft): Promise<void> {
  try {
    const sealed = await seal(local);
    if (sealed) await offlineDb.mailDrafts.put({ id, at: Date.now(), iv: sealed.iv, data: sealed.data });
  } catch {
    // Nothing kept.
  }
}

/** The kept state of a draft, or undefined (none, or sealed under a key that is gone). */
export async function loadLocalDraft(id: string): Promise<LocalDraft | undefined> {
  try {
    const record = await offlineDb.mailDrafts.get(id);
    return record ? await open<LocalDraft>(record) : undefined;
  } catch {
    return undefined;
  }
}

/** Removes the kept state: the server has it, the draft is gone, or the person chose to lose it. */
export async function dropLocalDraft(id: string): Promise<void> {
  try {
    await offlineDb.mailDrafts.delete(id);
  } catch {
    // Nothing to remove.
  }
}

/** The ids of drafts with a kept state, the most recently changed first. */
export async function localDraftIds(): Promise<string[]> {
  try {
    return (await offlineDb.mailDrafts.orderBy('at').reverse().toArray()).map((r) => r.id);
  } catch {
    return [];
  }
}
