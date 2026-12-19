/**
 * @file offlineDb.ts
 * @description IndexedDB storage (Dexie, database `harbour-offline`, version 4) for offline-first operation: the cached windows of the calendar (at most 16, least recently used dropped), the objects behind them, the contacts books' cards and sync positions, dinners, the ordered queue of writes, the clock and other meta values, and the `answers` table (version 2): the last answer of a few screens' requests (the household, the server config, the books), served before the network on the next visit, and the sealed mail tables (version 3): `mailBoxes`, `mailThreads` and `mailBodies` (see sync/mail/deviceMail.ts). The sealed `mailDrafts` table (version 4) holds the open draft's unsaved state (see sync/mail/deviceDrafts.ts).
 *
 * Used by: the sync engine, the window cache, the books sync and the stores.
 */
import Dexie, { type Table } from 'dexie';
import type { CalObject, Card, Meal, RangeAnswer } from '@/api/davTypes';

/** How many windows stay cached. */
export const MAX_WINDOWS = 16;

export interface WindowRecord {
  /** `from|to|tz|collectionsHash`. */
  key: string;
  version: string;
  fetchedAt: number;
  payload: RangeAnswer;
}

export type OpName =
  | 'event.create'
  | 'event.patch'
  | 'event.delete'
  | 'event.restore'
  | 'event.guests.update'
  | 'meal.upsert'
  | 'meal.delete'
  | 'card.create'
  | 'home.create'
  | 'card.patch'
  | 'card.move'
  | 'card.delete'
  | 'folder.create'
  | 'folder.patch'
  | 'folder.delete'
  | 'care.checkin'
  | 'care.checkin.undo'
  | 'mail.thread.action';

/** One queued write. `seq` orders replay: first in, first sent. */
export interface QueuedOp {
  seq?: number;
  /** The serialized hybrid logical clock at the moment of the change. */
  hlc: string;
  op: OpName;
  /** The id the write concerns (a temporary id for a create that has not been sent). */
  target: string;
  body: unknown;
  ifMatch?: string;
  attempts: number;
  /** Not before this time (ms). */
  nextAt: number;
  error?: string;
  /** The id of the person who made the change: a write is only ever sent as that person (see deviceOwner.ts). */
  owner?: string;
}

export interface OfflineCard extends Card {
  /** Lower-cased name for sorting and the local search. */
  sortName: string;
}

export interface BookState {
  id: string;
  modseq: number;
  ruleEpoch: number;
}

/** The last answer to one request, kept so the next visit starts from it (see answerCache). */
export interface AnswerRecord {
  key: string;
  /** The answer's ETag or other version; empty when it has none. */
  version: string;
  body: unknown;
  fetchedAt: number;
}

/** A sealed copy (AES-GCM): the nonce and the ciphertext. See sync/mail/deviceMail.ts. */
interface SealedRecord {
  iv: Uint8Array<ArrayBuffer>;
  data: ArrayBuffer;
}

/** The first page of a box or folder (`box:inbox:inbox`, `folder:<id>`); `version` is when it was kept. */
export interface MailBoxRecord extends SealedRecord {
  key: string;
  version: string;
}

/** The detail of a thread that was opened. */
export interface MailThreadRecord extends SealedRecord {
  id: string;
  account: string;
  openedAt: number;
}

/** One message body that was opened; `bytes` is its size before sealing. */
export interface MailBodyRecord extends SealedRecord {
  id: string;
  thread: string;
  account: string;
  bytes: number;
  openedAt: number;
}

/** The open draft's unsaved state, sealed; `at` is when it was kept (see sync/mail/deviceDrafts.ts). */
export interface MailDraftRecord extends SealedRecord {
  id: string;
  at: number;
}

export interface MetaRecord {
  key: string;
  value: unknown;
}

class HarbourOfflineDb extends Dexie {
  windows!: Table<WindowRecord, string>;
  objects!: Table<CalObject, string>;
  cards!: Table<OfflineCard, string>;
  books!: Table<BookState, string>;
  meals!: Table<Meal, string>;
  queue!: Table<QueuedOp, number>;
  meta!: Table<MetaRecord, string>;
  answers!: Table<AnswerRecord, string>;
  mailBoxes!: Table<MailBoxRecord, string>;
  mailThreads!: Table<MailThreadRecord, string>;
  mailBodies!: Table<MailBodyRecord, string>;
  mailDrafts!: Table<MailDraftRecord, string>;

  constructor() {
    super('harbour-offline');
    this.version(1).stores({
      windows: 'key, fetchedAt',
      objects: 'id, collection',
      cards: 'id, book, folder, sortName',
      books: 'id',
      meals: 'id, date',
      queue: '++seq',
      meta: 'key',
    });
    // Version 2 only adds a table: nothing to upgrade.
    this.version(2).stores({
      answers: 'key, fetchedAt',
    });
    // Version 3 adds the sealed mail tables: nothing to upgrade.
    this.version(3).stores({
      mailBoxes: 'key, version',
      mailThreads: 'id, account, openedAt',
      mailBodies: 'id, thread, account, openedAt',
    });
    // Version 4 adds the sealed unsaved drafts: nothing to upgrade.
    this.version(4).stores({
      mailDrafts: 'id, at',
    });
  }
}

export const offlineDb = new HarbourOfflineDb();

/** The person this device belongs to now (set by deviceOwner.ts when they sign in); null before anyone has. */
let currentOwner: string | null = null;

export function setQueueOwner(id: string | null): void {
  currentOwner = id;
}

/** True for a queued write the current person may send: their own. Before an owner is known (tests, first start) nothing is filtered. */
function ownedNow(op: QueuedOp): boolean {
  return currentOwner === null || op.owner === currentOwner;
}

const RETRY_BASE_MS = 2000;
const RETRY_MAX_MS = 5 * 60_000;

/** Adds a write to the end of the queue and returns its sequence number. */
export async function enqueue(op: Omit<QueuedOp, 'seq' | 'attempts' | 'nextAt'>): Promise<number> {
  return offlineDb.queue.add({ ...op, ...(currentOwner !== null ? { owner: currentOwner } : {}), attempts: 0, nextAt: 0 });
}

/** The queue in the order it was written. */
export async function pendingOps(): Promise<QueuedOp[]> {
  return (await offlineDb.queue.orderBy('seq').toArray()).filter(ownedNow);
}

export async function pendingCount(): Promise<number> {
  return (await offlineDb.queue.toArray()).filter(ownedNow).length;
}

export async function dequeue(seq: number): Promise<void> {
  await offlineDb.queue.delete(seq);
}

/** Counts a failed attempt and delays the next one with exponential backoff (2 s, 4 s, ... up to 5 minutes). */
export async function markFailed(seq: number, error: string): Promise<void> {
  const op = await offlineDb.queue.get(seq);
  if (!op) return;
  const attempts = op.attempts + 1;
  await offlineDb.queue.update(seq, { attempts, error, nextAt: Date.now() + Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** (attempts - 1)) });
}

export async function getMeta<T>(key: string): Promise<T | undefined> {
  const record = await offlineDb.meta.get(key);
  return record?.value as T | undefined;
}

export async function setMeta(key: string, value: unknown): Promise<void> {
  await offlineDb.meta.put({ key, value });
}
