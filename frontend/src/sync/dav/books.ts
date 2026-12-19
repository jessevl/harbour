/**
 * @file books.ts
 * @description The contacts book sync: each book (Family, Only mine) is kept whole in IndexedDB. A sync asks `GET /api/contacts/changes` with the position the device last had (`modseq.ruleEpoch`), applies the upserts and removals, follows the paging (1,000 cards an answer) and replaces the whole copy when the server says `reset`. The lists, the search and the sort read Dexie, so they are instant and work offline. The request is made by a function the contacts API supplies (`ChangesSource`), so this file does not depend on it.
 * Used by: the contacts screens, on start and on each `contacts/<id>` message.
 */
import type { BookChanges, Card } from '@/api/davTypes';
import { syncEvents } from '../engine/events';
import { offlineDb, type OfflineCard } from '../offlineDb';

/** Fetches the changes of a book since a position (`""` for everything). */
export type ChangesSource = (book: string, since: string) => Promise<BookChanges>;

/** A page of this many upserts means there may be more. */
export const BOOK_PAGE = 1000;

export function toOfflineCard(card: Card): OfflineCard {
  return { ...card, sortName: card.name.full.toLocaleLowerCase() };
}

/** The `since` of the next call: `modseq.ruleEpoch`, or empty for a book never synced. */
export async function bookPosition(book: string): Promise<string> {
  const state = await offlineDb.books.get(book);
  return state ? `${state.modseq}.${state.ruleEpoch}` : '';
}

/** Brings one book up to date. Returns how many cards it changed. */
export async function syncBook(book: string, source: ChangesSource): Promise<number> {
  let changed = 0;
  for (;;) {
    const answer = await source(book, await bookPosition(book));
    await offlineDb.transaction('rw', offlineDb.cards, offlineDb.books, async () => {
      if (answer.reset) await offlineDb.cards.where('book').equals(book).delete();
      await offlineDb.cards.bulkPut(answer.upserts.map(toOfflineCard));
      await offlineDb.cards.bulkDelete(answer.removed);
      await offlineDb.books.put({ id: book, modseq: answer.modseq, ruleEpoch: answer.ruleEpoch });
    });
    changed += answer.upserts.length + answer.removed.length;
    if (answer.upserts.length < BOOK_PAGE) break;
  }
  if (changed > 0) syncEvents.emit({ type: 'books-changed', book });
  return changed;
}

/** The cards of a book from the device, in name order. */
export async function cardsOfBook(book: string): Promise<OfflineCard[]> {
  return offlineDb.cards.where('book').equals(book).sortBy('sortName');
}
