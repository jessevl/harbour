/**
 * @file paletteIndex.ts
 * @description What the command palette searches on the device: the address book's cards, the instances of the cached calendar windows and the thread rows of the cached mail lists. They are read once, at idle after the first screen (the preloader asks for it beside the palette's code), and kept in memory, so the first Ctrl+K finds them ready and draws at once; every later open shows the kept copy and reads again at idle. The address book is brought up to date from the server at most every five minutes and never in the frame the palette opens in, because the first fetch writes every card to IndexedDB. Everything swallows failures: a device with nothing kept answers nothing.
 * Used by: usePaletteSearch and the idle preloader.
 */
import { getBooks } from '@/api/contactsApi';
import type { Card, Instance } from '@/api/davTypes';
import type { ThreadRow } from '@/api/mailTypes';
import { refreshBook } from '@/sync/dav/contactsOperations';
import { loadRecentThreads } from '@/sync/mail/deviceMail';
import { offlineDb } from '@/sync/offlineDb';

/** What the device holds to search. */
export interface Held {
  cards: Card[];
  instances: Instance[];
  threads: ThreadRow[];
}

export const NOTHING: Held = { cards: [], instances: [], threads: [] };

/** How long the address book is trusted before the palette asks for its changes again. */
const BOOK_FRESH_MS = 5 * 60_000;

let kept: Held = NOTHING;
let booksAt = 0;
let readAt = 0;
const watchers = new Set<(held: Held) => void>();

/** What was read last; the empty answer before anything was. */
export function heldNow(): Held {
  return kept;
}

/** Calls `watch` whenever a part is read again; returns the unsubscribe. */
export function watchHeld(watch: (held: Held) => void): () => void {
  watchers.add(watch);
  return () => void watchers.delete(watch);
}

function keep(patch: Partial<Held>): void {
  kept = { ...kept, ...patch };
  for (const watch of [...watchers]) watch(kept);
}

/** The instances of every cached window, each once (neighbouring windows overlap). */
async function readInstances(): Promise<Instance[]> {
  const byKey = new Map<string, Instance>();
  for (const window of await offlineDb.windows.toArray()) for (const instance of window.payload.instances) byKey.set(instance.key, instance);
  return [...byKey.values()];
}

const readCards = () => offlineDb.cards.toArray().then((cards) => keep({ cards }), () => undefined);

/** How long what was read is trusted before an open reads it again: short, because the windows and the lists fill as the person uses the app (the preload may have read an empty device). */
const READ_FRESH_MS = 2000;

/** Reads the three parts from the device, one after the other so no single task is long; what was read in the last two seconds is left as it is. */
export async function readHeld(): Promise<void> {
  if (Date.now() - readAt < READ_FRESH_MS) return;
  readAt = Date.now();
  await readCards();
  await readInstances().then((instances) => keep({ instances }), () => undefined);
  await loadRecentThreads().then((threads) => keep({ threads }), () => undefined);
}

/** Brings the address book up to date (only the changes travel, and only the cards the person may see come back), then reads the cards again. Offline, the device's copy stands. */
export function refreshCards(): void {
  if (Date.now() - booksAt < BOOK_FRESH_MS) return;
  booksAt = Date.now();
  getBooks()
    .then((books) => Promise.all(books.map((b) => refreshBook(b.id).catch(() => 0))))
    .then(readCards, () => undefined);
}

/** What the idle preloader runs after the palette's code: the first open then has everything in memory. */
export function warmPaletteIndex(): Promise<void> {
  return readHeld();
}
