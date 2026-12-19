/**
 * @file mailSavedApi.ts
 * @description The typed client of saved searches (docs/api/mail.md, "Saved searches": a person's searches pinned in the mail pane, kept on the server) and saved replies (docs/api/compose.md, "Saved replies": a person's own snippets and the Home mailbox's shared ones, in the compose set). Every answer is parsed without casts.
 * Used by: stores/savedSearchStore, stores/savedReplyStore.
 */
import { pb } from './client';
import { isRecord, str } from './parse';

export interface SavedSearch {
  id: string;
  name: string;
  /** The search as it is typed in the field (words and filters). */
  query: string;
  /** The account searched, or '' for all. */
  account: string;
}

export interface SavedReply {
  id: string;
  name: string;
  /** Shared by the adults (the Home mailbox's); otherwise the person's own. */
  shared: boolean;
  body: { text: string; html: string };
  updated: string;
}

const list = (data: unknown): unknown[] => (Array.isArray(data) ? data : []);
const id = encodeURIComponent;

export function parseSavedSearch(data: unknown): SavedSearch {
  const d = isRecord(data) ? data : {};
  return { id: str(d.id), name: str(d.name), query: str(d.query), account: str(d.account) };
}

export function parseSavedReply(data: unknown): SavedReply {
  const d = isRecord(data) ? data : {};
  const body = isRecord(d.body) ? d.body : {};
  return { id: str(d.id), name: str(d.name), shared: d.shared === true, body: { text: str(body.text), html: str(body.html) }, updated: str(d.updated) };
}

export async function listSavedSearches(): Promise<SavedSearch[]> {
  return list(await pb.send('/api/mail/searches', { method: 'GET' })).map(parseSavedSearch);
}

/** Pins a search; the same search pinned again answers the pin there is. */
export async function saveSearch(input: { query: string; account: string; name?: string }): Promise<SavedSearch> {
  return parseSavedSearch(await pb.send('/api/mail/searches', { method: 'POST', body: { ...input } }));
}

export async function deleteSavedSearch(search: string): Promise<void> {
  await pb.send(`/api/mail/searches/${id(search)}`, { method: 'DELETE' });
}

export async function listSavedReplies(): Promise<SavedReply[]> {
  return list(await pb.send('/api/mail/replies', { method: 'GET' })).map(parseSavedReply);
}

export interface SavedReplyInput {
  name?: string;
  body?: { text: string; html: string };
  shared?: boolean;
}

export async function createSavedReply(input: SavedReplyInput): Promise<SavedReply> {
  return parseSavedReply(await pb.send('/api/mail/replies', { method: 'POST', body: { ...input } }));
}

export async function updateSavedReply(reply: string, input: SavedReplyInput): Promise<SavedReply> {
  return parseSavedReply(await pb.send(`/api/mail/replies/${id(reply)}`, { method: 'PATCH', body: { ...input } }));
}

export async function deleteSavedReply(reply: string): Promise<void> {
  await pb.send(`/api/mail/replies/${id(reply)}`, { method: 'DELETE' });
}
