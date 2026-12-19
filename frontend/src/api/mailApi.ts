/**
 * @file mailApi.ts
 * @description The typed client of docs/api/mail.md: accounts and the sign-in test, folders (made, renamed, deleted and indexed at the provider), the boxes of All accounts with the Inbox chips and a folder's threads, a thread with its messages and its actions (Archive, move, chip, star and read), the body of a message (a sandboxed document), attachments as blobs, the sender allow list for images, findings and their actions, Add to Drift, search, rules and their order, Move to Home mailbox and its Undo, and the realtime topic `mail/<account>`. Every list is parsed without casts. Taking a thread for the review (`setThreadOwner`) stays in familyApi, which the review already uses.
 * Used by: the mail stores and the mail screens.
 */
import { ClientResponseError } from 'pocketbase';
import { pb } from './client';
import { subscribeTopics } from './familyApi';
import { isRecord } from './parse';
import { apiQuery, NO_FILTERS, type MailFilters } from '@/lib/mailSearchQuery';
import { parseAccount, parseBody, parseDiscovered, parseFinding, parseFolder, parseHit, parseRule, parseThreadDetail, parseThreadRow } from './mailParse';
import type {
  Box,
  MailAlias,
  BoxAnswer,
  BulkAnswer,
  BulkChange,
  ChipFilter,
  Discovered,
  DriftCopy,
  Finding,
  HomeMove,
  MailAccount,
  MailFolder,
  MailRule,
  MessageBody,
  Reminder,
  SearchAnswer,
  SignInFailure,
  ThreadDetail,
  ThreadRow,
  UpdatesSummary,
} from './mailTypes';

const list = (data: unknown): unknown[] => (Array.isArray(data) ? data : []);
const id = encodeURIComponent;
const post = async (path: string, body?: Record<string, unknown>): Promise<unknown> => pb.send(path, { method: 'POST', body: body ?? {} });

// ----- accounts

export async function listAccounts(): Promise<MailAccount[]> {
  return list(await pb.send('/api/mail/accounts', { method: 'GET' })).map(parseAccount);
}

/** Asks the server for the settings of an address (`404` when nothing answers, `422` for Gmail). */
export async function discover(address: string): Promise<Discovered> {
  return parseDiscovered(await post('/api/mail/discover', { address }));
}

export interface NewAccount {
  address: string;
  name: string;
  password: string;
  home: boolean;
  username?: string;
  /** Server details, only when discovery found nothing. */
  imap?: { host: string; port: number; security: string };
  smtp?: { host: string; port: number; security: string };
  lan?: boolean;
}

export async function createAccount(input: NewAccount): Promise<MailAccount> {
  return parseAccount(await post('/api/mail/accounts', { ...input }));
}

/** Saves an account's signature as the compose set's HTML (a picture in it as a data URI); any adult may change the Home mailbox's. */
export async function saveSignature(account: string, signatureHtml: string): Promise<MailAccount> {
  return parseAccount(await pb.send(`/api/mail/accounts/${id(account)}`, { method: 'PATCH', body: { signatureHtml } }));
}

/** Replaces an account's list of extra addresses (the server checks them: valid, no duplicates, not the account's own). */
export async function saveAliases(account: string, aliases: MailAlias[]): Promise<MailAccount> {
  return parseAccount(await pb.send(`/api/mail/accounts/${id(account)}`, { method: 'PATCH', body: { aliases } }));
}

/** The addresses the provider itself lets a JMAP account send from (its Identities); empty for IMAP. */
export async function listIdentities(account: string): Promise<MailAlias[]> {
  const data: unknown = await pb.send(`/api/mail/accounts/${id(account)}/identities`, { method: 'GET' });
  return (Array.isArray(data) ? data : []).map((a: unknown) => {
    const x = typeof a === 'object' && a !== null ? (a as Record<string, unknown>) : {};
    return { address: typeof x.address === 'string' ? x.address : '', name: typeof x.name === 'string' ? x.name : '', signature: '', signatureHtml: '' };
  });
}

export async function deleteAccount(account: string, address: string): Promise<void> {
  await pb.send(`/api/mail/accounts/${id(account)}`, { method: 'DELETE', body: { address } });
}

export async function syncAccount(account: string): Promise<void> {
  await post(`/api/mail/accounts/${id(account)}/sync`);
}

/** The sign-in test's failure in a `422` answer, or null for any other error. */
export function signInFailure(error: unknown): SignInFailure | null {
  if (!(error instanceof ClientResponseError) || error.status !== 422) return null;
  const data: unknown = error.response.data;
  if (!isRecord(data)) return null;
  const { step, reason, detail } = data;
  if ((step !== 'imap' && step !== 'smtp' && step !== 'jmap') || typeof reason !== 'string') return null;
  const known = reason === 'auth' || reason === 'tls' || reason === 'connect' || reason === 'timeout' || reason === 'protocol' ? reason : 'protocol';
  return { step, reason: known, detail: typeof detail === 'string' ? detail : '' };
}

// ----- folders and boxes

export async function listFolders(account: string): Promise<MailFolder[]> {
  return list(await pb.send('/api/mail/folders', { method: 'GET', query: { account } })).map(parseFolder);
}

function parseThreads(data: unknown): ThreadRow[] {
  return isRecord(data) ? list(data.threads).map(parseThreadRow) : [];
}

/** The Inbox's Updates row, or null when nothing is under Updates. */
function parseUpdates(data: unknown): UpdatesSummary | null {
  if (!isRecord(data) || typeof data.count !== 'number' || data.count <= 0) return null;
  return { count: data.count, unread: typeof data.unread === 'number' ? data.unread : 0, threads: parseThreads(data) };
}

function nextCursor(data: unknown): string {
  return isRecord(data) && typeof data.next === 'string' ? data.next : '';
}

/** Makes a folder at the provider (under `parent`, a folder id, when given). */
export async function createFolder(account: string, name: string, parent = ''): Promise<MailFolder> {
  return parseFolder(await post('/api/mail/folders', parent ? { account, name, parent } : { account, name }));
}

/** Renames a folder at the provider, or starts (or stops) indexing it. */
export async function patchFolder(folder: string, body: { name: string } | { indexed: boolean }): Promise<MailFolder> {
  return parseFolder(await pb.send(`/api/mail/folders/${id(folder)}`, { method: 'PATCH', body }));
}

/** Deletes a folder, with the mail in it, at the provider. */
export async function deleteFolder(folder: string): Promise<void> {
  await pb.send(`/api/mail/folders/${id(folder)}`, { method: 'DELETE' });
}

/** Reads every unread message of a folder at the provider. */
export async function readAllInFolder(folder: string): Promise<void> {
  await pb.send(`/api/mail/folders/${id(folder)}/read-all`, { method: 'POST' });
}

/** Deletes everything in the account's Trash or Spam at the provider, for good; the server wants the confirmation. */
export async function emptyFolder(folder: string): Promise<void> {
  await pb.send(`/api/mail/folders/${id(folder)}/empty`, { method: 'POST', body: { confirm: true } });
}

/** A box of All accounts; for the Inbox, `chip` says the Inbox (without Updates, whose first page says what its Updates row shows) or Updates. */
export async function getBox(box: Box, chip: ChipFilter, before = ''): Promise<BoxAnswer> {
  const params: Record<string, string | number> = { limit: 50 };
  if (box === 'inbox') params.chip = chip;
  if (before) params.before = before;
  const data: unknown = await pb.send(`/api/mail/boxes/${id(box)}`, { method: 'GET', query: params });
  const first = !before && isRecord(data);
  const answer: BoxAnswer = { threads: [...(first ? parseThreads({ threads: data.noReply }) : []), ...(first ? parseThreads({ threads: data.backFromSnooze }) : []), ...parseThreads(data)], next: nextCursor(data) };
  const updates = first ? parseUpdates(data.updates) : null;
  if (updates) answer.updates = updates;
  return answer;
}

export async function getFolderThreads(folder: string, before = ''): Promise<BoxAnswer> {
  const data: unknown = await pb.send(`/api/mail/folders/${id(folder)}/threads`, { method: 'GET', query: before ? { before, limit: 50 } : { limit: 50 } });
  return { threads: parseThreads(data), next: nextCursor(data) };
}

// ----- threads

export async function getThread(thread: string): Promise<ThreadDetail> {
  return parseThreadDetail(await pb.send(`/api/mail/threads/${id(thread)}`, { method: 'GET' }));
}

/** Archive and its Undo, move, chip, flags, mute and snooze; the caller reloads what it shows. */
export async function threadAction(thread: string, action: 'archive' | 'unarchive' | 'move' | 'chip' | 'flags' | 'mute' | 'snooze', body: Record<string, unknown> = {}): Promise<void> {
  await post(`/api/mail/threads/${id(thread)}/${action}`, body);
}

/** Moves a thread of one of the person's accounts into the Home mailbox (the originals go to Trash); answers with the token that undoes it. */
export async function moveThreadHome(thread: string): Promise<HomeMove> {
  return parseHomeMove(await post(`/api/mail/threads/${id(thread)}/home`, {}), thread);
}

/** Takes a move to the Home mailbox back: the originals return from Trash and the copies leave the Home mailbox. */
export async function undoThreadHome(thread: string, undo: string): Promise<void> {
  await post(`/api/mail/threads/${id(thread)}/home/undo`, { undo });
}

function parseHomeMove(data: unknown, fallbackThread = ''): HomeMove {
  const d = isRecord(data) ? data : {};
  return { thread: typeof d.thread === 'string' ? d.thread : fallbackThread, moved: typeof d.moved === 'number' ? d.moved : 0, undo: typeof d.undo === 'string' ? d.undo : '' };
}

/** Block sender: moves the thread to Spam and makes (or turns on) the rule that sends the sender's later mail there; answers the thread and the rule. */
export async function blockSender(thread: string, address: string): Promise<{ thread: ThreadRow; rule: MailRule }> {
  const d: unknown = await post(`/api/mail/threads/${id(thread)}/block`, { address });
  const r = isRecord(d) ? d : {};
  return { thread: parseThreadRow(r.thread), rule: parseRule(r.rule) };
}

/** Stars or unstars a thread, marks it read or unread, at the provider; answers the thread as it is now. */
export async function setThreadFlags(thread: string, flags: { flagged?: boolean; seen?: boolean }): Promise<ThreadRow> {
  return parseThreadRow(await post(`/api/mail/threads/${id(thread)}/flags`, { ...flags }));
}

// ----- reading

export async function getBody(message: string, options: { peek: boolean; theme: 'light' | 'dark' }): Promise<MessageBody> {
  return parseBody(await pb.send(`/api/mail/messages/${id(message)}/body`, { method: 'GET', query: { peek: options.peek ? 1 : 0, theme: options.theme } }));
}

/** Leaves the sender's list after the person confirmed: `done` when Harbour called the list, else the id of the draft made from a mailto link. Throws when the list refused (502). */
export async function unsubscribe(message: string): Promise<{ done: true } | { draft: string }> {
  const data = await post(`/api/mail/messages/${id(message)}/unsubscribe`);
  if (isRecord(data) && data.done === true) return { done: true };
  if (isRecord(data) && typeof data.id === 'string' && data.id !== '') return { draft: data.id };
  throw new Error('The list gave no answer Harbour understands.');
}

/** Allows (or blocks again) remote images from a sender, for the signed-in person. */
export async function putSenderImages(address: string, images: boolean): Promise<void> {
  await pb.send(`/api/mail/senders/${id(address)}`, { method: 'PUT', body: { images } });
}

async function fetchAttachment(message: string, part: string, inline: boolean): Promise<Blob> {
  const response = await fetch(`${pb.baseURL}/api/mail/messages/${id(message)}/attachments/${id(part)}${inline ? '?inline=1' : ''}`, { headers: { Authorization: pb.authStore.token } });
  if (!response.ok) throw new Error(`The attachment could not be downloaded (${response.status})`);
  return response.blob();
}

/** Downloads an attachment as a blob and hands it to the browser under its own name. */
export async function downloadAttachment(message: string, part: string, name: string): Promise<void> {
  const url = URL.createObjectURL(await fetchAttachment(message, part, false));
  const link = document.createElement('a');
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

/** A picture's bytes for the preview. The server serves it inline only when its bytes are a raster picture; any other answer is refused here, so a part that is not one is never drawn. */
export async function pictureBlob(message: string, part: string): Promise<Blob> {
  const blob = await fetchAttachment(message, part, true);
  if (!blob.type.startsWith('image/')) throw new Error('That attachment is not a picture.');
  return blob;
}

/** Opens a PDF in a new tab. The tab is opened first, inside the click, so the browser does not take it for a pop-up; when the server does not serve the bytes as a PDF the tab closes and the file downloads instead. */
export async function openPdfInTab(message: string, part: string, name: string): Promise<void> {
  const tab = window.open('', '_blank');
  try {
    const blob = await fetchAttachment(message, part, true);
    if (blob.type !== 'application/pdf') throw new Error('That attachment is not a PDF.');
    const url = URL.createObjectURL(blob);
    if (tab) tab.location.href = url;
    else window.location.assign(url);
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  } catch (error) {
    tab?.close();
    if (error instanceof Error && error.message === 'That attachment is not a PDF.') return downloadAttachment(message, part, name);
    throw error;
  }
}

// ----- findings

/** `response` answers an invitation finding (Accept, Maybe, Decline); `edits` change an event or bring finding before it is added. */
export async function acceptFinding(finding: string, edits?: Record<string, unknown>, response?: 'accepted' | 'tentative' | 'declined'): Promise<Finding> {
  return parseFinding(await post(`/api/mail/findings/${id(finding)}/accept`, { ...(edits ? { edits } : {}), ...(response ? { response } : {}) }));
}

/** Adds the picked events (UIDs) of a calendar-file finding to `calendar` (a collection id; empty means the Family calendar). */
export async function acceptIcsFinding(finding: string, picks: readonly string[], calendar: string): Promise<Finding> {
  return parseFinding(await post(`/api/mail/findings/${id(finding)}/accept`, { picks, ...(calendar ? { calendar } : {}) }));
}

export async function dismissFinding(finding: string): Promise<Finding> {
  return parseFinding(await post(`/api/mail/findings/${id(finding)}/dismiss`));
}

export async function undoFinding(finding: string): Promise<Finding> {
  return parseFinding(await post(`/api/mail/findings/${id(finding)}/undo`));
}

/** Add to Drift: the text to copy and where Drift is; the server records the copy. */
export async function driftFinding(finding: string): Promise<DriftCopy> {
  const data: unknown = await post(`/api/mail/findings/${id(finding)}/drift`);
  const d = isRecord(data) ? data : {};
  return { text: typeof d.text === 'string' ? d.text : '', url: typeof d.url === 'string' ? d.url : '' };
}

/** The signed-in person's Drift address; empty hides Add to Drift. */
export async function getDriftUrl(): Promise<string> {
  const data: unknown = await pb.send('/api/me/drift', { method: 'GET' });
  return isRecord(data) && typeof data.url === 'string' ? data.url : '';
}

// ----- search and rules

/** Searches mail by words and filters; the words may be empty when a filter is set. */
/** `index: true` asks Harbour's own index only (instant, `provider=0`); the provider's own search is added otherwise. `signal` cancels a search that the next key has replaced. */
export async function searchMail(q: string, filters: MailFilters = NO_FILTERS, { index = false, signal }: { index?: boolean; signal?: AbortSignal } = {}): Promise<SearchAnswer> {
  const data: unknown = await pb.send('/api/mail/search', { method: 'GET', ...(signal ? { signal } : {}), query: { ...apiQuery(q, filters), ...(index ? { provider: '0' } : {}) } });
  const d = isRecord(data) ? data : {};
  const provider = d.provider === 'partial' || d.provider === 'failed' ? d.provider : 'done';
  return { hits: list(d.hits).map(parseHit), provider };
}

export async function listRules(): Promise<MailRule[]> {
  return list(await pb.send('/api/mail/rules', { method: 'GET' })).map(parseRule);
}

export async function patchRule(rule: string, body: Record<string, unknown>): Promise<MailRule> {
  return parseRule(await pb.send(`/api/mail/rules/${id(rule)}`, { method: 'PATCH', body }));
}

export async function deleteRule(rule: string): Promise<void> {
  await pb.send(`/api/mail/rules/${id(rule)}`, { method: 'DELETE' });
}

/** Puts the rules of one list (the caller's, or the Home mailbox's) in this order; answers with every rule. */
export async function orderRules(ids: readonly string[]): Promise<MailRule[]> {
  return list(await post('/api/mail/rules/order', { ids: [...ids] })).map(parseRule);
}

// ----- realtime

/** Calls `onMessage` when mail changes in any of the accounts, with the ids of the threads the message says were removed. */
export function subscribeMail(accounts: readonly string[], onMessage: (removed: string[]) => void): () => void {
  return subscribeTopics(
    accounts.map((account) => `mail/${account}`),
    (data) => onMessage(isRecord(data) ? list(data.removed).filter((id): id is string => typeof id === 'string') : []),
  );
}

// ----- several threads

/** One change to up to 100 threads; threads in more than one account are fine, the server groups them. */
export async function bulkThreads(ids: readonly string[], change: BulkChange): Promise<BulkAnswer> {
  const data = await post('/api/mail/threads/bulk', { ids: [...ids], ...change });
  const d = isRecord(data) ? data : {};
  return {
    done: list(d.threads).flatMap((t) => (isRecord(t) && typeof t.id === 'string' ? [t.id] : [])),
    home: list(d.home).map((m) => parseHomeMove(m)),
    failed: list(d.failed).flatMap((f) => (isRecord(f) && typeof f.id === 'string' ? [{ id: f.id, error: typeof f.error === 'string' ? f.error : '' }] : [])),
  };
}

// ----- reminders ("Remind me if nobody replies")

function parseReminder(data: unknown): Reminder[] {
  if (!isRecord(data) || typeof data.id !== 'string' || typeof data.due !== 'string') return [];
  return [{ id: data.id, due: data.due, thread: parseThreadRow(data.thread) }];
}

/** The person's reminders, soonest first. */
export async function listReminders(): Promise<Reminder[]> {
  const data: unknown = await pb.send('/api/mail/reminders', { method: 'GET' });
  return list(data).flatMap(parseReminder);
}

/** Looks for a reply in a thread (or in a mail just sent, by its outbox row) at `due`; a thread with a null `due` loses its reminder. */
export async function setReminder(target: { thread: string } | { outbox: string }, due: string | null): Promise<void> {
  await post('/api/mail/reminders', { ...target, due });
}
