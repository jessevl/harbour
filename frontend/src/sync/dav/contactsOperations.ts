/**
 * @file contactsOperations.ts
 * @description The queued writes of the address book: change a card's fields, move a card to a folder, delete it. Each changes the card on the device first (so lists and counts follow at once), stamps the clock and joins the ordered queue; the queue processor sends it through the sender registered here, which then takes the book's changes so the device holds what the server holds. Creating a card or a home is not queued: the screen needs the new id, so it asks the server at once and says so when it cannot (contactsApi, then `refreshBook`).
 * Used by: the contacts screens, and the engine (`registerContactSenders` at start).
 */
import { ClientResponseError } from 'pocketbase';
import { deleteCard, getChanges, patchCard, type CardPatch } from '@/api/contactsApi';
import type { Card, FieldChange } from '@/api/davTypes';
import { applyChanges } from '@/lib/contactsEdit';
import { syncEvents } from '../engine/events';
import { getHLC, serializeHLC } from '../engine/hlc';
import { persistHLCState } from '../engine/hlcState';
import { scheduleSync } from '../engine/scheduler';
import { enqueue, offlineDb, type QueuedOp } from '../offlineDb';
import { syncBook, toOfflineCard } from './books';
import { registerSender, type SendOutcome } from './send';

/** What `card.patch` queues: the book (to sync after) and the change. */
interface PatchOp extends CardPatch {
  book: string;
}

interface DeleteOp {
  book: string;
}

let registered = false;

/** Adds the senders of the contacts writes to the queue processor. Calling it twice adds them once. */
export function registerContactSenders(): void {
  if (registered) return;
  registered = true;
  registerSender('card.patch', sendPatch);
  registerSender('card.delete', sendDelete);
}

/** A 412 says the card changed elsewhere (its body carries the card as it is now): the book is read again so the list shows it, then the queue drops the write. */
async function refreshOn412(book: string, error: unknown): Promise<never> {
  if (error instanceof ClientResponseError && error.status === 412) await refreshBook(book).catch(() => undefined);
  throw error;
}

async function sendPatch(op: QueuedOp): Promise<SendOutcome> {
  const { book, ...patch } = op.body as PatchOp;
  const answer = await patchCard(op.target, patch).catch((error: unknown) => refreshOn412(book, error));
  await refreshBook(book);
  return { conflicts: answer.conflicts };
}

async function sendDelete(op: QueuedOp): Promise<SendOutcome> {
  const { book } = op.body as DeleteOp;
  await deleteCard(op.target, op.ifMatch ? { ifMatch: op.ifMatch } : {}).catch((error: unknown) => refreshOn412(book, error));
  await refreshBook(book);
  return {};
}

/** Takes the book's changes from the server (after a write of ours, or when a `contacts/<book>` message says it changed). */
export async function refreshBook(book: string): Promise<number> {
  return syncBook(book, getChanges);
}

async function record(op: 'card.patch' | 'card.delete', target: string, body: PatchOp | DeleteOp, ifMatch?: string): Promise<void> {
  const hlc = serializeHLC(getHLC().tick());
  await enqueue({ hlc, op, target, body, ...(ifMatch ? { ifMatch } : {}) });
  void persistHLCState().catch(() => undefined);
  syncEvents.emit({ type: 'books-changed', book: (body as { book: string }).book });
  scheduleSync();
}

/** Changes fields of a card: the device shows them at once, and the server writes only those lines into the card's own text, so the ETag changes and the phones fetch the card. */
export async function queueCardEdit(card: Card, changes: Record<string, FieldChange>): Promise<void> {
  await offlineDb.cards.put(toOfflineCard(applyChanges(card, changes)));
  await record('card.patch', card.id, { book: card.book, changes });
}

/** Moves a card to a folder of its book (`""` for none). A column write on the server: phones fetch nothing. */
export async function queueMoveToFolder(card: Card, folder: string): Promise<void> {
  await offlineDb.cards.put(toOfflineCard({ ...card, folder }));
  await record('card.patch', card.id, { book: card.book, folder });
}

/** Deletes a card; its home, if any, loses it as a member when the server's answer is taken. */
export async function queueCardDelete(card: Card): Promise<void> {
  await offlineDb.cards.delete(card.id);
  await record('card.delete', card.id, { book: card.book }, card.etag);
}
