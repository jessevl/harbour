/**
 * @file composeParse.ts
 * @description Reads compose.md's JSON into the types of composeTypes without casts: a field of the wrong type falls back to its empty value, so one odd row never breaks a list.
 * Used by: composeApi.
 */
import { isRecord, str } from './parse';
import type { CacheInfo, Draft, DraftAttachment, DraftKind, DraftRemind, FreeTimes, Member, OutboxRow, Recipient, RecipientHit, SendResult, UnknownSender } from './composeTypes';

const num = (value: unknown, fallback = 0): number => (typeof value === 'number' && Number.isFinite(value) ? value : fallback);
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);
const strs = (value: unknown): string[] => list(value).filter((item): item is string => typeof item === 'string');
const rec = (value: unknown): Record<string, unknown> => (isRecord(value) ? value : {});

function parseMember(data: unknown): Member {
  const d = rec(data);
  return { name: str(d.name), address: str(d.address), role: str(d.role) };
}

export function parseRecipient(data: unknown): Recipient {
  const d = rec(data);
  return { name: str(d.name), address: str(d.address), card: str(d.card), home: str(d.home), members: list(d.members).map(parseMember) };
}

const KINDS: readonly DraftKind[] = ['new', 'reply', 'reply-all', 'forward'];

export function parseAttachment(data: unknown): DraftAttachment {
  const d = rec(data);
  return { id: str(d.id), name: str(d.name), type: str(d.type), size: num(d.size), inline: d.inline === true };
}

function parseRemind(data: unknown): DraftRemind | undefined {
  const r = rec(data);
  if (r.kind === 'in' && str(r.id)) return { kind: 'in', id: str(r.id), label: str(r.label) };
  if (r.kind === 'at' && str(r.at)) return { kind: 'at', at: str(r.at), words: str(r.words) };
  return undefined;
}

export function parseDraft(data: unknown): Draft {
  const d = rec(data);
  const body = rec(d.body);
  const remind = parseRemind(d.remind);
  return {
    id: str(d.id),
    account: str(d.account),
    from: str(d.from),
    thread: str(d.thread),
    kind: KINDS.find((k) => k === d.kind) ?? 'new',
    to: list(d.to).map(parseRecipient),
    cc: list(d.cc).map(parseRecipient),
    bcc: list(d.bcc).map(parseRecipient),
    subject: str(d.subject),
    body: { text: str(body.text), html: str(body.html) },
    attachments: list(d.attachments).map(parseAttachment),
    savedAt: str(d.savedAt),
    providerSavedAt: str(d.providerSavedAt),
    version: num(d.version),
    writer: str(d.writer),
    savedBy: str(d.savedBy),
    ...(remind ? { remind } : {}),
  };
}

export function parseRecipientHit(data: unknown): RecipientHit {
  const d = rec(data);
  return { kind: d.kind === 'home' ? 'home' : 'person', home: str(d.home), name: str(d.name), address: str(d.address), card: str(d.card), members: list(d.members).map(parseMember), homes: strs(d.homes) };
}

export function parseSendResult(data: unknown): SendResult {
  const d = rec(data);
  return {
    outbox: str(d.outbox),
    undoUntil: str(d.undoUntil),
    sendAt: typeof d.sendAt === 'string' ? d.sendAt : null,
  };
}

export function parseOutboxRow(data: unknown): OutboxRow {
  const d = rec(data);
  return {
    id: str(d.id),
    account: str(d.account),
    draft: str(d.draft),
    subject: str(d.subject),
    to: strs(d.to),
    sendAt: typeof d.sendAt === 'string' ? d.sendAt : null,
    undoUntil: str(d.undoUntil),
    state: d.state === 'sending' || d.state === 'failed' ? d.state : 'waiting',
    error: str(d.error),
  };
}

export function parseFree(data: unknown): FreeTimes {
  const d = rec(data);
  return { slots: list(d.slots).map((s) => ({ start: str(rec(s).start), end: str(rec(s).end) })), text: str(d.text) };
}

export function parseUnknownSender(data: unknown): UnknownSender {
  const d = rec(data);
  return { address: str(d.address), name: str(d.name), messages: num(d.messages), last: str(d.last) };
}

export function parseCache(data: unknown): CacheInfo {
  const d = rec(data);
  return { bytes: num(d.bytes), cap: num(d.cap), messages: num(d.messages), oldestUse: str(d.oldestUse) };
}
