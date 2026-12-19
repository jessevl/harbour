/**
 * @file contactsApi.ts
 * @description The typed client of docs/api/contacts.md: the books with their folders and counts, the changes of a book (the `ChangesSource` the books sync takes), the Family book's cards, one card, creating cards and homes, changing and deleting a card, Coming up, With us, duplicates and merge, paste-to-parse, import, and the `contacts/<book>` realtime topic. With the fixtures switch on (api/fixtures/mode.ts) the same calls are answered by an in-memory address book, loaded as a separate chunk.
 * Used by: the contacts operations and store, and the contacts screens.
 */
import { pb } from './client';
import type { BookChanges, Card, FieldChange, Instance } from './davTypes';
import type { CardInput, ComingUp, ContactBook, DuplicateGroup, HomeInput, HomeResult, ImportResult, OnDuplicate, ParseResult, WithUs } from './contactsTypes';
import { fixtureMode } from './fixtures/mode';
import { isRecord } from './parse';
import type { Person } from './types';

/** The most upserts one answer of `GET /api/contacts/changes` holds. */
const CHANGES_PAGE = 1000;

async function fixtures() {
  return import('./fixtures/contactsServer');
}

/** Gives the fixtures the household's people, so the Our household cards point at them. A no-op against the real server. */
export async function prepareContactFixtures(people: readonly Person[]): Promise<void> {
  if (fixtureMode()) (await fixtures()).setContactPeople([...people]);
}

function listOf<T>(data: unknown): T[] {
  return Array.isArray(data) ? (data as T[]) : [];
}

export async function getBooks(): Promise<ContactBook[]> {
  if (fixtureMode()) return (await fixtures()).books();
  return listOf<ContactBook>(await pb.send('/api/contacts/books', { method: 'GET' }));
}

/** The `ChangesSource` of the books sync (`since` is `modseq.ruleEpoch` or empty). */
export async function getChanges(book: string, since: string): Promise<BookChanges> {
  if (fixtureMode()) return (await fixtures()).changes(book, since);
  const data: unknown = await pb.send('/api/contacts/changes', { method: 'GET', query: { book, since } });
  if (!isRecord(data) || !Array.isArray(data.upserts)) throw new Error('The address book answered in a shape this app does not know');
  return data as unknown as BookChanges;
}

/** Every card of the Family book, read page by page (Settings picks a helper's card from them). Empty when there is no Family book. */
export async function getFamilyCards(): Promise<Card[]> {
  const book = (await getBooks()).find((b) => b.family);
  if (!book) return [];
  const cards: Card[] = [];
  let since = '';
  for (;;) {
    const page = await getChanges(book.id, since);
    cards.push(...page.upserts);
    since = `${page.modseq}.${page.ruleEpoch}`;
    if (page.upserts.length < CHANGES_PAGE) return cards;
  }
}

export async function getCard(id: string): Promise<Card> {
  if (fixtureMode()) return (await fixtures()).card(id);
  return (await pb.send(`/api/contacts/cards/${encodeURIComponent(id)}`, { method: 'GET' })) as Card;
}

export async function createCard(book: string, folder: string | undefined, card: CardInput): Promise<Card> {
  if (fixtureMode()) return (await fixtures()).createCard(book, folder, card);
  return (await pb.send('/api/contacts/cards', { method: 'POST', body: { book, ...(folder ? { folder } : {}), card } })) as Card;
}

export async function createHome(body: HomeInput): Promise<HomeResult> {
  if (fixtureMode()) return (await fixtures()).createHome(body);
  return (await pb.send('/api/contacts/homes', { method: 'POST', body })) as HomeResult;
}

export interface CardPatch {
  changes?: Record<string, FieldChange>;
  /** A folder id, or empty for unfiled. */
  folder?: string;
}

export async function patchCard(id: string, patch: CardPatch): Promise<{ card: Card; conflicts: string[] }> {
  if (fixtureMode()) return (await fixtures()).patchCard(id, patch.changes, patch.folder);
  const data: unknown = await pb.send(`/api/contacts/cards/${encodeURIComponent(id)}`, { method: 'PATCH', body: patch });
  return { card: (isRecord(data) ? data.card : undefined) as Card, conflicts: isRecord(data) ? listOf<string>(data.conflicts) : [] };
}

export async function deleteCard(id: string, options: { ifMatch?: string; withMembers?: boolean } = {}): Promise<void> {
  if (fixtureMode()) return (await fixtures()).deleteCard(id, options.withMembers === true);
  await pb.send(`/api/contacts/cards/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    query: { withMembers: options.withMembers === true ? 'true' : 'false' },
    headers: options.ifMatch ? { 'If-Match': options.ifMatch } : {},
  });
}

export async function getComingUp(weeks = 6): Promise<ComingUp[]> {
  if (fixtureMode()) return (await fixtures()).comingUp(weeks);
  return listOf<ComingUp>(await pb.send('/api/contacts/coming-up', { method: 'GET', query: { weeks: String(weeks) } }));
}

export async function getWithUs(id: string): Promise<WithUs> {
  if (fixtureMode()) return (await fixtures()).withUs(id);
  const data: unknown = await pb.send(`/api/contacts/cards/${encodeURIComponent(id)}/with-us`, { method: 'GET' });
  return { instances: isRecord(data) ? listOf<Instance>(data.instances).map((i) => ({ ...i, for: i.for ?? [] })) : [], mail: isRecord(data) ? listOf(data.mail) : [] };
}

export async function getDuplicates(): Promise<DuplicateGroup[]> {
  if (fixtureMode()) return (await fixtures()).duplicates();
  return listOf<DuplicateGroup>(await pb.send('/api/contacts/duplicates', { method: 'GET' }));
}

export async function dismissDuplicate(cards: string[]): Promise<void> {
  if (fixtureMode()) return (await fixtures()).dismiss(cards);
  await pb.send('/api/contacts/duplicates/dismiss', { method: 'POST', body: { cards } });
}

export async function mergeCards(keep: Card, drop: Card): Promise<Card> {
  if (fixtureMode()) return (await fixtures()).merge(keep.id, drop.id, { keep: keep.etag, drop: drop.etag });
  return (await pb.send('/api/contacts/merge', { method: 'POST', body: { keep: keep.id, drop: drop.id, etags: { keep: keep.etag, drop: drop.etag } } })) as Card;
}

export async function parseText(text: string): Promise<ParseResult> {
  if (fixtureMode()) return (await fixtures()).parse(text);
  const data: unknown = await pb.send('/api/contacts/parse', { method: 'POST', body: { text } });
  const d = isRecord(data) ? data : {};
  return { ...(d as unknown as ParseResult), knowsVia: listOf(d.knowsVia), spans: listOf(d.spans), matches: listOf(d.matches) };
}

/** A job id comes back instead of the result for more than 200 cards; `followImportJob` waits for its result. */
export type ImportAnswer = ImportResult | { job: string };

export async function importContacts(file: File, book: string, folder: string | undefined, onDuplicate: OnDuplicate): Promise<ImportAnswer> {
  if (fixtureMode()) return (await fixtures()).importCards(file, book, folder);
  const form = new FormData();
  form.append('file', file);
  form.append('book', book);
  if (folder) form.append('folder', folder);
  form.append('onDuplicate', onDuplicate);
  return (await pb.send('/api/contacts/import', { method: 'POST', body: form })) as ImportAnswer;
}

export interface JobStatus {
  id: string;
  state: 'pending' | 'running' | 'done' | 'failed';
  error: string;
  done: number;
  total: number;
  result?: ImportResult;
}

const JOB_POLL_MS = 1000;

/** Follows an import job at `GET /api/jobs/{id}` until it is done; its result is the same as an immediate import's. */
export async function followImportJob(job: string, onProgress: (status: JobStatus) => void): Promise<ImportResult> {
  for (;;) {
    const data: unknown = await pb.send(`/api/jobs/${encodeURIComponent(job)}`, { method: 'GET' });
    const d = isRecord(data) ? data : {};
    const state = d.state === 'done' || d.state === 'failed' || d.state === 'running' ? d.state : 'pending';
    const status: JobStatus = { id: job, state, error: typeof d.error === 'string' ? d.error : '', done: typeof d.done === 'number' ? d.done : 0, total: typeof d.total === 'number' ? d.total : 0, ...(isRecord(d.result) ? { result: d.result as unknown as ImportResult } : {}) };
    onProgress(status);
    if (state === 'failed') throw new Error(status.error || 'The import failed');
    if (state === 'done') return status.result ?? { added: 0, merged: 0, skipped: 0, failed: [] };
    await new Promise((resolve) => setTimeout(resolve, JOB_POLL_MS));
  }
}

/** What a `contacts/<book>` message carries (docs/api/contacts.md, Realtime): never card data. */
export interface ContactsMessage {
  book: string;
  modseq?: number;
  ruleEpoch?: number;
  changed?: string[];
  removed?: string[];
}

const canStream = () => typeof EventSource !== 'undefined';

/** Calls `onMessage` for each message of a book's topic. Returns the unsubscribe function. */
export function subscribeContacts(bookId: string, onMessage: (message: ContactsMessage) => void): () => void {
  if (fixtureMode() || !canStream()) return () => undefined;
  const topic = `contacts/${bookId}`;
  void pb.realtime
    .subscribe(topic, (data: unknown) => {
      if (isRecord(data) && typeof data.book === 'string') onMessage(data as unknown as ContactsMessage);
    })
    .catch(() => undefined);
  return () => void pb.realtime.unsubscribe(topic).catch(() => undefined);
}
