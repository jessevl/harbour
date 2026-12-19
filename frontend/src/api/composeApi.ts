/**
 * @file composeApi.ts
 * @description The typed client of docs/api/compose.md: drafts (create, read, save with their version, discard, attach with progress, the versions realtime announces), the addresses to send from, recipients by home, Send and Send later, Undo and the outbox, free times, and the mail cache, unknown senders and Drift address that Settings and New contact read. A save with an old version answers 409 with the current draft; `saveDraft` hands that draft back instead of throwing.
 * Used by: the compose store and the screens that start a reply.
 */
import { ClientResponseError } from 'pocketbase';
import { pb } from './client';
import { subscribeTopics } from './familyApi';
import { isRecord } from './parse';
import { parseAttachment, parseCache, parseDraft, parseFree, parseOutboxRow, parseRecipientHit, parseSendResult, parseUnknownSender } from './composeParse';
import type { CacheInfo, Draft, DraftAttachment, DraftInput, DraftRemind, FreeTimes, FromAddress, OutboxRow, RecipientHit, SendResult, UnknownSender } from './composeTypes';

const list = (data: unknown): unknown[] => (Array.isArray(data) ? data : []);
const enc = encodeURIComponent;

export interface NewDraft {
  account?: string;
  kind: 'new' | 'reply' | 'reply-all' | 'forward';
  replyTo?: string;
  forward?: string;
}

export async function createDraft(input: NewDraft): Promise<Draft> {
  return parseDraft(await pb.send('/api/mail/drafts', { method: 'POST', body: { ...input } }));
}

export async function listDrafts(): Promise<Draft[]> {
  return list(await pb.send('/api/mail/drafts', { method: 'GET' })).map(parseDraft);
}

export async function getDraft(id: string): Promise<Draft> {
  return parseDraft(await pb.send(`/api/mail/drafts/${enc(id)}`, { method: 'GET' }));
}

export type SaveResult = { status: 'saved'; draft: Draft } | { status: 'stale'; draft: Draft };

/** Saves the fields; an old version comes back as `stale` with the server's draft (409). */
export async function saveDraft(id: string, input: DraftInput): Promise<SaveResult> {
  try {
    return { status: 'saved', draft: parseDraft(await pb.send(`/api/mail/drafts/${enc(id)}`, { method: 'PUT', body: { ...input } })) };
  } catch (error) {
    if (error instanceof ClientResponseError && error.status === 409 && isRecord(error.response.data) && isRecord(error.response.data.draft)) {
      return { status: 'stale', draft: parseDraft(error.response.data.draft) };
    }
    throw error;
  }
}

/** Keeps the Send menu's reminder with the draft (null clears it); it makes no new version of the draft. */
export async function setDraftRemind(id: string, remind: DraftRemind | null): Promise<void> {
  await pb.send(`/api/mail/drafts/${enc(id)}/remind`, { method: 'PUT', body: { remind } });
}

/** Discards a draft; `keepalive` lets the request finish while the page is closing. */
export async function discardDraft(id: string, keepalive = false): Promise<void> {
  await pb.send(`/api/mail/drafts/${enc(id)}`, { method: 'DELETE', keepalive });
}

/**
 * Attaches a file. With `onProgress` it is sent with XMLHttpRequest, the one browser API that reports an upload's progress (fetch does not); the token is the one PocketBase's own requests carry, and a refusal throws the same ClientResponseError.
 */
/** The attachment of an upload's answer, and the version the draft has now (`draftVersion`). */
function parsedUpload(data: unknown): { attachment: DraftAttachment; version: number } {
  return { attachment: parseAttachment(data), version: isRecord(data) && typeof data.draftVersion === 'number' ? data.draftVersion : 0 };
}

export async function attachFile(draft: string, file: File, onProgress?: (sent: number) => void, inline = false): Promise<{ attachment: DraftAttachment; version: number }> {
  const path = `/api/mail/drafts/${enc(draft)}/attachments`;
  const form = new FormData();
  form.append('file', file);
  // The flag goes after the file: the server reads the form whole either way.
  if (inline) form.append('inline', '1');
  if (!onProgress || typeof XMLHttpRequest === 'undefined') return parsedUpload(await pb.send(path, { method: 'POST', body: form }));
  const url = pb.buildURL(path);
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', url);
    if (pb.authStore.token) xhr.setRequestHeader('Authorization', pb.authStore.token);
    xhr.upload.onprogress = (event) => onProgress(event.loaded);
    xhr.onload = () => {
      let data: unknown;
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        data = null;
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(parsedUpload(data));
      else reject(new ClientResponseError({ url, status: xhr.status, response: isRecord(data) ? data : {} }));
    };
    xhr.onerror = () => reject(new ClientResponseError({ url, status: 0, response: {} }));
    xhr.send(form);
  });
}

/** Follows an account's topic for its drafts' new versions (`draftVersions`: id to version, 0 once a draft is gone). Returns the unsubscribe function. */
export function subscribeDraftVersions(account: string, onVersions: (versions: Record<string, number>) => void): () => void {
  return subscribeTopics([`mail/${account}`], (data) => {
    if (!isRecord(data) || !isRecord(data.draftVersions)) return;
    const versions: Record<string, number> = {};
    for (const [id, v] of Object.entries(data.draftVersions)) if (typeof v === 'number') versions[id] = v;
    onVersions(versions);
  });
}

/** A picture of a draft for the editor to show: its bytes, fetched with the person's token (an img tag cannot carry it). */
export async function draftPictureBlob(draft: string, attachment: string): Promise<Blob> {
  const res = await fetch(pb.buildURL(`/api/mail/drafts/${enc(draft)}/attachments/${enc(attachment)}`), { headers: pb.authStore.token ? { Authorization: pb.authStore.token } : {} });
  if (!res.ok) throw new Error('The picture could not be fetched.');
  const blob = await res.blob();
  if (!blob.type.startsWith('image/')) throw new Error('That attachment is not a picture.');
  return blob;
}

/** Takes a file off the draft; the version the draft has now. */
export async function removeAttachment(draft: string, attachment: string): Promise<number> {
  const answer: unknown = await pb.send(`/api/mail/drafts/${enc(draft)}/attachments/${enc(attachment)}`, { method: 'DELETE' });
  return isRecord(answer) && typeof answer.draftVersion === 'number' ? answer.draftVersion : 0;
}

export async function listFrom(): Promise<FromAddress[]> {
  return list(await pb.send('/api/mail/from', { method: 'GET' })).map((item) => {
    const d = isRecord(item) ? item : {};
    return { account: typeof d.account === 'string' ? d.account : '', address: typeof d.address === 'string' ? d.address : '', name: typeof d.name === 'string' ? d.name : '', home: d.home === true, alias: d.alias === true };
  });
}

export async function searchRecipients(q: string): Promise<RecipientHit[]> {
  return list(await pb.send('/api/mail/recipients', { method: 'GET', query: { q, limit: 10 } })).map(parseRecipientHit);
}

export async function sendDraft(draft: string, version: number, sendAt?: string): Promise<SendResult> {
  return parseSendResult(await pb.send(`/api/mail/drafts/${enc(draft)}/send`, { method: 'POST', body: sendAt ? { version, sendAt } : { version } }));
}

/** Undo: the draft the message came from, which opens again; null when there was none. */
export async function undoSend(outbox: string): Promise<string | null> {
  const data: unknown = await pb.send(`/api/mail/outbox/${enc(outbox)}`, { method: 'DELETE' });
  return isRecord(data) && typeof data.draft === 'string' && data.draft !== '' ? data.draft : null;
}

export async function listOutbox(): Promise<OutboxRow[]> {
  return list(await pb.send('/api/mail/outbox', { method: 'GET' })).map(parseOutboxRow);
}

export async function retryOutbox(outbox: string): Promise<void> {
  await pb.send(`/api/mail/outbox/${enc(outbox)}/retry`, { method: 'POST', body: {} });
}

export async function freeTimes(query: { from: string; days: number; minutes: number; people: readonly string[]; lang?: string; draft?: string }): Promise<FreeTimes> {
  const params: Record<string, string | number> = { from: query.from, days: query.days, minutes: query.minutes };
  if (query.people.length > 0) params.people = query.people.join(',');
  if (query.lang) params.lang = query.lang;
  if (query.draft) params.draft = query.draft;
  return parseFree(await pb.send('/api/mail/free', { method: 'GET', query: params }));
}

export async function listUnknownSenders(): Promise<UnknownSender[]> {
  return list(await pb.send('/api/mail/senders/unknown', { method: 'GET', query: { limit: 10 } })).map(parseUnknownSender);
}

export async function getCache(): Promise<CacheInfo> {
  return parseCache(await pb.send('/api/mail/cache', { method: 'GET' }));
}

export async function emptyCache(): Promise<void> {
  await pb.send('/api/mail/cache', { method: 'DELETE' });
}

export async function putDriftUrl(url: string): Promise<void> {
  await pb.send('/api/me/drift', { method: 'PUT', body: { url } });
}
