/**
 * @file senderCard.ts
 * @description What the sender's card on a mail knows about an address: whether a contact has it (found through the recipients search, which reads the Family book and the person's own Only mine), which book that card is in ("Family book" or "Only mine"), the home it belongs to ("The de Vries home"), and the books a new contact can be added to. The answer is kept for a minute so a second hover does not ask again; adding a contact forgets it. Words only; the card itself is src/ui/SenderCard.
 * Used by: the sender card (src/ui/SenderCard).
 */
import { getBooks, getCard, createCard } from '@/api/contactsApi';
import type { ContactBook } from '@/api/contactsTypes';
import { searchRecipients } from '@/api/composeApi';

export interface SenderKnown {
  /** The card's id when a contact has the address, else ''. */
  card: string;
  /** "Family book" or "Only mine" for a known address, else ''. */
  book: string;
  /** The Family-book home the card belongs to, or ''. */
  home: string;
  /** The books a new contact can go in. */
  writable: { id: string; label: string }[];
}

/** The book's words: the Family book, or the person's own. */
export function bookLabel(book: Pick<ContactBook, 'family'>): string {
  return book.family ? 'Family book' : 'Only mine';
}

const KEEP_MS = 60_000;
const known = new Map<string, { at: number; value: Promise<SenderKnown> }>();

/** Forgets what was found (after a contact was added, and in tests). */
export function forgetSender(): void {
  known.clear();
}

async function find(address: string): Promise<SenderKnown> {
  const lower = address.trim().toLowerCase();
  const [hits, books] = await Promise.all([searchRecipients(lower).catch(() => []), getBooks().catch(() => [] as ContactBook[])]);
  const writable = books.filter((b) => !b.readOnly).map((b) => ({ id: b.id, label: bookLabel(b) }));
  const hit = hits.find((h) => h.kind === 'person' && h.address.toLowerCase() === lower && h.card !== '');
  if (!hit) return { card: '', book: '', home: '', writable };
  const card = await getCard(hit.card).catch(() => null);
  const book = card ? books.find((b) => b.id === card.book) : undefined;
  return { card: hit.card, book: book ? bookLabel(book) : 'Family book', home: hit.homes[0] ?? '', writable };
}

/** What the address's card knows; one answer per address for a minute. */
export function lookUpSender(address: string, now = Date.now()): Promise<SenderKnown> {
  const key = address.trim().toLowerCase();
  const held = known.get(key);
  if (held && now - held.at < KEEP_MS) return held.value;
  const value = find(key);
  known.set(key, { at: now, value });
  value.catch(() => known.delete(key));
  return value;
}

/** Adds the sender to a book as a person with that address; the name is the one the mail shows, else the part before the @. */
export async function addSender(book: string, name: string, address: string): Promise<void> {
  const full = name.trim() !== '' && name.trim().toLowerCase() !== address.toLowerCase() ? name.trim() : address.split('@')[0] ?? address;
  const space = full.indexOf(' ');
  await createCard(book, undefined, {
    kind: 'individual',
    name: space > 0 ? { full, given: full.slice(0, space), family: full.slice(space + 1) } : { full, given: full },
    emails: [{ value: address }],
  });
  forgetSender();
}
