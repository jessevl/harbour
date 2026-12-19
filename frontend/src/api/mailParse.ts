/**
 * @file mailParse.ts
 * @description Reads the mail API's JSON into the types of mailTypes without casts: a field of the wrong type falls back to its empty value, so one odd row never breaks the list. The finding payloads are read only for the fields the screens show.
 * Used by: mailApi.
 */
import { HUES, type Hue } from './types';
import { isRecord, str } from './parse';
import {
  FINDING_KINDS,
  type AiText,
  type Attachment,
  type Discovered,
  type Endpoint,
  type Finding,
  type FindingKind,
  type FindingState,
  type FoundEvent,
  type MailAccount,
  type MailEvent,
  type MailFolder,
  type MailRule,
  type MessageBody,
  type MessageRow,
  type Participant,
  type SearchHit,
  type ThreadAi,
  type ThreadDetail,
  type ThreadRow,
  type Unsubscribe,
} from './mailTypes';

const num = (value: unknown, fallback = 0): number => (typeof value === 'number' && Number.isFinite(value) ? value : fallback);
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);
const strs = (value: unknown): string[] => list(value).filter((item): item is string => typeof item === 'string');
const rec = (value: unknown): Record<string, unknown> => (isRecord(value) ? value : {});

function oneOf<T extends string>(value: unknown, options: readonly T[], fallback: T): T {
  return options.find((option) => option === value) ?? fallback;
}

function parseEndpoint(data: unknown): Endpoint | null {
  if (!isRecord(data)) return null;
  return { host: str(data.host), port: num(data.port), security: oneOf(data.security, ['tls', 'starttls', 'none'], 'tls') };
}

export function parseAccount(data: unknown): MailAccount {
  const d = rec(data);
  const progress = isRecord(d.progress) ? { done: num(d.progress.done), total: num(d.progress.total) } : null;
  return {
    id: str(d.id),
    address: str(d.address),
    name: str(d.name),
    owner: str(d.owner),
    home: d.home === true,
    protocol: oneOf(d.protocol, ['imap', 'jmap'], 'imap'),
    auth: oneOf(d.auth, ['password', 'xoauth2'], 'password'),
    imap: parseEndpoint(d.imap),
    smtp: parseEndpoint(d.smtp),
    state: oneOf(d.state, ['indexing', 'ok', 'syncing', 'failing', 'reconnect', 'disconnected'], 'ok'),
    error: str(d.error),
    lastSyncAt: str(d.lastSyncAt),
    progress,
    lan: d.lan === true,
    signature: str(d.signature),
    signatureHtml: str(d.signatureHtml),
    aliases: list(d.aliases).map((a) => {
      const x = rec(a);
      return { address: str(x.address), name: str(x.name), signature: str(x.signature), signatureHtml: str(x.signatureHtml) };
    }),
  };
}

export function parseDiscovered(data: unknown): Discovered {
  const d = rec(data);
  return {
    address: str(d.address),
    protocol: oneOf(d.protocol, ['imap', 'jmap'], 'imap'),
    source: str(d.source),
    imap: parseEndpoint(d.imap),
    smtp: parseEndpoint(d.smtp),
    jmapUrl: str(rec(d.jmap).url),
    username: str(d.username),
    provider: str(d.provider),
    note: str(d.note),
  };
}

export function parseFolder(data: unknown): MailFolder {
  const d = rec(data);
  return {
    id: str(d.id),
    account: str(d.account),
    path: str(d.path),
    name: str(d.name),
    role: oneOf(d.role, ['inbox', 'archive', 'sent', 'drafts', 'trash', 'junk', 'snoozed', ''], ''),
    indexed: d.indexed === true,
    count: num(d.count),
    parent: str(d.parent),
  };
}

export function parseParticipant(data: unknown): Participant {
  const d = rec(data);
  const hue: Hue | null = HUES.find((h) => h === d.hue) ?? null;
  return { name: str(d.name), address: str(d.address), me: d.me === true, card: str(d.card), hue, org: str(d.org), photo: str(d.photo) };
}

export function parseThreadRow(data: unknown): ThreadRow {
  const d = rec(data);
  const f = rec(d.findings);
  const aiLine = parseAiText(d.aiLine);
  return {
    id: str(d.id),
    account: str(d.account),
    subject: str(d.subject),
    who: str(d.who),
    participants: list(d.participants).map(parseParticipant),
    count: num(d.count, 1),
    unread: d.unread === true,
    lastDate: str(d.lastDate),
    snippet: str(d.snippet),
    chip: d.chip === 'updates' ? 'updates' : '',
    chipManual: d.chipManual === true,
    inbox: d.inbox === true,
    folders: strs(d.folders),
    hasAttachments: d.hasAttachments === true,
    findings: {
      offered: num(f.offered),
      accepted: num(f.accepted),
      kinds: list(f.kinds).flatMap((kind): FindingKind[] => FINDING_KINDS.filter((k) => k === kind)),
      line: str(f.line),
    },
    muted: d.muted === true,
    draft: d.draft === true,
    flagged: d.flagged === true,
    home: d.home === true,
    snoozedUntil: str(d.snoozedUntil),
    woke: d.woke === true,
    noReply: d.noReply === true,
    ...(aiLine ? { aiLine } : {}),
  };
}

function parseAttachment(data: unknown): Attachment {
  const d = rec(data);
  return { part: str(d.part), name: str(d.name), type: str(d.type), size: num(d.size), inline: d.inline === true };
}

function parseMessage(data: unknown): MessageRow {
  const d = rec(data);
  return {
    id: str(d.id),
    messageId: str(d.messageId),
    from: parseParticipant(d.from),
    to: list(d.to).map(parseParticipant),
    cc: list(d.cc).map(parseParticipant),
    date: str(d.date),
    snippet: str(d.snippet),
    seen: d.seen === true,
    flagged: d.flagged === true,
    answered: d.answered === true,
    folder: str(d.folder),
    attachments: list(d.attachments).map(parseAttachment),
    findings: strs(d.findings),
  };
}

function parseWhen(data: unknown): { dateTime: string; tzid: string } | null {
  return isRecord(data) && typeof data.dateTime === 'string' ? { dateTime: data.dateTime, tzid: str(data.tzid) } : null;
}

function parseFoundEvent(data: unknown): FoundEvent | null {
  if (!isRecord(data)) return null;
  return {
    summary: str(data.summary),
    start: parseWhen(data.start),
    end: parseWhen(data.end),
    allDay: data.allDay === true,
    location: str(data.location),
    for: strs(data.for),
    car: data.car === true,
    arriveBy: typeof data.arriveBy === 'string' ? data.arriveBy : null,
    role: data.role === 'pickup' || data.role === 'dropoff' ? data.role : null,
  };
}

/** An invite finding carries `title`, `start` and `end` as wall-clock strings (docs/api/mail.md): a bare date is all day. */
function inviteEvent(invite: Record<string, unknown>): FoundEvent | null {
  const start = str(invite.start);
  if (start === '') return null;
  const end = typeof invite.end === 'string' && invite.end !== '' ? { dateTime: invite.end, tzid: '' } : null;
  return { summary: str(invite.title), start: { dateTime: start, tzid: '' }, end, allDay: start.length === 10, location: '', for: [], car: false, arriveBy: null, role: null };
}

function parseIcsTime(data: unknown): string | null {
  if (!isRecord(data)) return null;
  if (typeof data.date === 'string' && data.date !== '') return data.date;
  return typeof data.dateTime === 'string' && data.dateTime !== '' ? data.dateTime : null;
}

/** A calendar file's name and events (the mail's finding, and the calendar's import preview). */
export function parseIcs(data: unknown): Finding['ics'] {
  if (!isRecord(data)) return null;
  const events = list(data.events).map(rec).flatMap((e) => {
    const start = parseIcsTime(e.start);
    return start === null || str(e.uid) === '' ? [] : [{ uid: str(e.uid), summary: str(e.summary), start, end: parseIcsTime(e.end), allDay: e.allDay === true, location: str(e.location), rrule: typeof e.rrule === 'string' ? e.rrule : null, known: e.known === true }];
  });
  return { name: str(data.name), events };
}

function carChange(data: unknown): { car?: boolean } {
  const car = rec(data).car;
  return typeof car === "boolean" ? { car } : {};
}

export function parseFinding(data: unknown): Finding {
  const d = rec(data);
  const invite = isRecord(d.invite) ? d.invite : null;
  const match = isRecord(d.match) && typeof d.match.object === 'string' ? d.match : null;
  const result = isRecord(d.result) ? d.result : null;
  return {
    id: str(d.id),
    thread: str(d.thread),
    message: str(d.message),
    kind: oneOf<FindingKind>(d.kind, FINDING_KINDS, 'event'),
    state: oneOf<FindingState>(d.state, ['offered', 'known', 'accepted', 'dismissed', 'superseded'], 'offered'),
    confidence: num(d.confidence),
    evidence: str(d.evidence),
    event: parseFoundEvent(d.event),
    invite: invite
      ? {
          method: invite.method === 'CANCEL' ? 'CANCEL' : 'REQUEST',
          organizer: typeof invite.organizer === 'string' ? { name: '', address: invite.organizer } : { name: str(rec(invite.organizer).name), address: str(rec(invite.organizer).address) },
          event: isRecord(invite.event) ? parseFoundEvent(invite.event) : inviteEvent(invite),
        }
      : null,
    ics: parseIcs(d.ics),
    match: match ? { object: str(match.object), recurrenceId: typeof match.recurrenceId === 'string' ? match.recurrenceId : null, changes: carChange(match.changes) } : null,
    result: result ? { kind: str(result.kind), objects: list(result.objects).map(rec).map((o) => ({ collection: str(o.collection), id: str(o.id) })).filter((o) => o.id !== ''), ...(str(result.answer) !== '' ? { answer: str(result.answer) } : {}) } : null,
    drift: isRecord(d.drift) && typeof d.drift.copiedAt === 'string' ? { copiedAt: d.drift.copiedAt } : null,
    supersededBy: typeof d.supersededBy === 'string' ? d.supersededBy : null,
  };
}

function parseMailEvent(data: unknown): MailEvent {
  const d = rec(data);
  return { collection: str(d.collection), object: str(d.object), title: str(d.title), start: str(d.start), end: str(d.end), allDay: d.allDay === true };
}

/** A line by Compass; null without text. */
export function parseAiText(data: unknown): AiText | null {
  if (!isRecord(data) || str(data.text).trim() === '') return null;
  return { text: str(data.text), model: str(data.model) };
}

/** What Compass wrote about a thread; null when nothing usable. */
export function parseThreadAi(data: unknown): ThreadAi | null {
  if (!isRecord(data)) return null;
  const out: ThreadAi = {};
  const gist = parseAiText(data.gist);
  if (gist) out.gist = gist;
  const replies = rec(data.replies);
  const texts = strs(replies.replies).filter((r) => r.trim() !== '').slice(0, 3);
  if (texts.length > 0 && str(replies.message) !== '') out.replies = { message: str(replies.message), replies: texts, model: str(replies.model) };
  const recipe = rec(data.recipe);
  if (str(recipe.title).trim() !== '' && str(recipe.message) !== '') {
    out.recipe = { message: str(recipe.message), title: str(recipe.title), servings: num(recipe.servings), ingredients: strs(recipe.ingredients), steps: strs(recipe.steps), model: str(recipe.model) };
  }
  return out.gist || out.replies || out.recipe ? out : null;
}

export function parseThreadDetail(data: unknown): ThreadDetail {
  const d = rec(data);
  const ai = parseThreadAi(d.ai);
  return {
    thread: parseThreadRow(d.thread),
    messages: list(d.messages).map(parseMessage),
    findings: list(d.findings).map(parseFinding),
    events: list(d.events).map(parseMailEvent).filter((e) => e.object !== '' && e.start !== ''),
    ...(ai ? { ai } : {}),
  };
}

/** The list-leaving offer of a body; null when absent or empty. */
function parseUnsubscribe(data: unknown): Unsubscribe | null {
  if (!isRecord(data)) return null;
  const http = str(data.http);
  const mailto = str(data.mailto);
  if (http === '' && mailto === '') return null;
  return { oneClick: data.oneClick === true && http !== '', http, mailto };
}

export function parseBody(data: unknown): MessageBody {
  const d = rec(data);
  const images = rec(d.images);
  const trackers = rec(d.trackers);
  return {
    id: str(d.id),
    format: d.format === 'html' ? 'html' : 'text',
    html: str(d.html),
    text: str(d.text),
    quoted: { folded: rec(d.quoted).folded === true },
    images: { remote: num(images.remote), blocked: images.blocked === true, sender: str(images.sender) },
    trackers: { pixels: num(trackers.pixels), links: num(trackers.links) },
    attachments: list(d.attachments).map(parseAttachment),
    cached: d.cached === true,
    unsubscribe: parseUnsubscribe(d.unsubscribe),
    height: num(d.height, 400),
    truncated: d.truncated === true,
    designed: d.designed === true,
  };
}

export function parseHit(data: unknown): SearchHit {
  const d = rec(data);
  return { thread: str(d.thread), message: str(d.message), subject: str(d.subject), from: { name: str(rec(d.from).name), address: str(rec(d.from).address) }, date: str(d.date), snippet: str(d.snippet), where: strs(d.where), hasAttachments: d.hasAttachments === true };
}

/** A rule's chip: `updates`, or `inbox` for the Inbox (an older server's `all` and `family` say the same). */
function ruleChip(value: unknown): MailRule['action']['chip'] {
  if (value === 'updates') return 'updates';
  return value === 'inbox' || value === 'all' || value === 'family' ? 'inbox' : '';
}

export function parseRule(data: unknown): MailRule {
  const d = rec(data);
  const match = rec(d.match);
  const action = rec(d.action);
  return {
    id: str(d.id),
    owner: str(d.owner),
    account: str(d.account),
    order: num(d.order),
    name: str(d.name),
    builtin: d.builtin === 'updates' || d.builtin === 'family' ? d.builtin : '',
    match: { from: strs(match.from), listId: str(match.listId), subject: str(match.subject), automated: match.automated === true, family: match.family === true },
    action: { chip: ruleChip(action.chip), folder: str(action.folder), to: action.to === 'spam' || action.to === 'trash' ? action.to : '' },
    enabled: d.enabled !== false,
  };
}
