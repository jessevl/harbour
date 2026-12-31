/**
 * @file mailTypes.ts
 * @description The shapes of docs/api/mail.md: accounts and their sign-in test, folders, the thread row a box or folder lists, a thread with its messages, findings and the events made from it, the body of a message, and search hits. Hand-written, as the contract is; the finding payloads keep only the fields the screens read.
 * Used by: mailApi, the mail stores, the mail screens and Settings › Mail accounts.
 */
import type { Hue } from './types';

/** The boxes of All accounts that list threads (Drafts and Scheduled are compose's own pages). */
export const BOXES = ['inbox', 'snoozed', 'sent', 'archive', 'spam', 'trash'] as const;
export type Box = (typeof BOXES)[number];

/** Where Inbox mail is: in the Inbox, or under Updates (one row at the top of the Inbox opens them). */
export const CHIPS = ['inbox', 'updates'] as const;
export type ChipFilter = (typeof CHIPS)[number];
/** A thread's own chip: Updates, or none (in the Inbox). */
export type ThreadChip = '' | 'updates';

export type MailProtocol = 'imap' | 'jmap';
export type AccountState = 'indexing' | 'ok' | 'syncing' | 'failing' | 'reconnect' | 'disconnected';

export interface Endpoint {
  host: string;
  port: number;
  security: 'tls' | 'starttls' | 'none';
}

export interface MailAccount {
  id: string;
  address: string;
  name: string;
  /** The owner's id; empty for the Home mailbox. */
  owner: string;
  home: boolean;
  protocol: MailProtocol;
  auth: 'password' | 'xoauth2';
  imap: Endpoint | null;
  smtp: Endpoint | null;
  state: AccountState;
  error: string;
  lastSyncAt: string;
  progress: { done: number; total: number } | null;
  lan: boolean;
  /** The signature written under new mail from this account (plain text, at most 2,000 letters). */
  signature: string;
  /** The signature as the compose set's HTML, a picture in it as a data URI; a plain signature from before reads as paragraphs. */
  signatureHtml: string;
  /** The extra addresses the person sends from (the provider's own JMAP identities are read apart). */
  aliases: MailAlias[];
}

/** One extra address of an account; an empty name or signature means the account's. */
export interface MailAlias {
  address: string;
  name: string;
  signature: string;
  /** The signature as the rich editor wrote it (its picture a data URI); empty for a plain one or none. */
  signatureHtml: string;
}

/** What `POST /api/mail/discover` found for an address. */
export interface Discovered {
  address: string;
  protocol: MailProtocol;
  source: string;
  imap: Endpoint | null;
  smtp: Endpoint | null;
  jmapUrl: string;
  username: string;
  provider: string;
  note: string;
}

/** Why a sign-in test failed (`422` with `data.step` and `data.reason`). */
export interface SignInFailure {
  step: 'imap' | 'smtp' | 'jmap';
  reason: 'auth' | 'tls' | 'connect' | 'timeout' | 'protocol';
  detail: string;
}

export interface MailFolder {
  id: string;
  account: string;
  path: string;
  name: string;
  role: 'inbox' | 'archive' | 'sent' | 'drafts' | 'trash' | 'junk' | 'snoozed' | '';
  indexed: boolean;
  count: number;
  parent: string;
}

export interface Participant {
  name: string;
  address: string;
  me: boolean;
  card: string;
  hue: Hue | null;
  /** The registrable domain of an organisation sender, whose logo the avatar may show; absent or "" for a person. */
  org?: string;
  /** The path of the picture on the sender's Family-book card; absent or "" when it has none. */
  photo?: string;
}

export interface FindingSummary {
  offered: number;
  accepted: number;
  kinds: FindingKind[];
  /** "2 found: an event, an invitation", or "Added to the calendar · 1 left to decide". */
  line: string;
}

export interface ThreadRow {
  id: string;
  account: string;
  subject: string;
  who: string;
  participants: Participant[];
  count: number;
  unread: boolean;
  lastDate: string;
  snippet: string;
  chip: ThreadChip;
  /** The chip was set by hand; it holds until a newer message arrives. */
  chipManual: boolean;
  /** A message of the thread is in the Inbox. */
  inbox: boolean;
  folders: string[];
  hasAttachments: boolean;
  findings: FindingSummary;
  muted: boolean;
  draft: boolean;
  flagged: boolean;
  home: boolean;
  /** When Harbour wakes the thread (ISO with the household offset); empty when it is not waiting. */
  snoozedUntil: string;
  /** It woke in the last 24 hours: the Inbox leads with it under "Back from snooze". */
  woke: boolean;
  /** A reminder found no reply in the last 7 days: the Inbox leads with it under "No reply yet". */
  noReply?: boolean;
  /** What is in the newest mail in one line, written by Compass; absent when there is none. */
  aiLine?: AiText;
}

/** A line Compass wrote and the model that wrote it (the AI mark names it). */
export interface AiText {
  text: string;
  model: string;
}

/** What Compass wrote about a thread: each piece only when there is one. */
export interface ThreadAi {
  /** One line on who asks what, for a thread of four mails or more. */
  gist?: AiText;
  /** Two or three short replies to the newest mail, written as the reader. */
  replies?: { message: string; replies: string[]; model: string };
  /** A recipe in one of the mails, for "Add to meals". */
  recipe?: { message: string; title: string; servings: number; ingredients: string[]; steps: string[]; model: string };
}

/** A page of a box or a folder. */
export interface BoxAnswer {
  threads: ThreadRow[];
  next: string;
  /** The Inbox's first page: what its Updates row says; absent when nothing is under Updates. */
  updates?: UpdatesSummary;
}

/** What is under Updates: how many threads, how many unread, and the newest few. */
export interface UpdatesSummary {
  count: number;
  unread: number;
  threads: ThreadRow[];
}

export interface Attachment {
  part: string;
  name: string;
  type: string;
  size: number;
  inline: boolean;
}

export interface MessageRow {
  id: string;
  messageId: string;
  from: Participant;
  to: Participant[];
  cc: Participant[];
  date: string;
  snippet: string;
  seen: boolean;
  flagged: boolean;
  answered: boolean;
  folder: string;
  attachments: Attachment[];
  findings: string[];
}

export const FINDING_KINDS = ['event', 'invite', 'ics'] as const;
export type FindingKind = (typeof FINDING_KINDS)[number];
export type FindingState = 'offered' | 'known' | 'accepted' | 'dismissed' | 'superseded';

export interface FoundEvent {
  summary: string;
  start: { dateTime: string; tzid: string } | null;
  end: { dateTime: string; tzid: string } | null;
  allDay: boolean;
  location: string;
  for: string[];
  car: boolean;
  arriveBy: string | null;
  role: 'pickup' | 'dropoff' | null;
}

export interface FoundInvite {
  method: 'REQUEST' | 'CANCEL';
  organizer: { name: string; address: string };
  event: FoundEvent | null;
}

/** One event of a calendar file. `start` and `end` are a date (all-day, `end` exclusive) or a wall-clock date-time in the household's zone. */
export interface FoundIcsEvent {
  uid: string;
  summary: string;
  start: string;
  end: string | null;
  allDay: boolean;
  location: string;
  rrule: string | null;
  /** Already stored under this UID and saying the same; an event that differs is not known, and adding it updates the stored one. */
  known: boolean;
}

/** A plain calendar file that came with a message (a school year, a club season): the person picks which events to add. */
export interface FoundIcs {
  name: string;
  events: FoundIcsEvent[];
}

export interface Finding {
  id: string;
  thread: string;
  message: string;
  kind: FindingKind;
  state: FindingState;
  confidence: number;
  evidence: string;
  event: FoundEvent | null;
  invite: FoundInvite | null;
  ics: FoundIcs | null;
  /** An existing calendar instance this finding is about: with `changes` the action is Update, without it the finding is known. */
  match: { object: string; recurrenceId: string | null; changes: { car?: boolean } } | null;
  /** What an accept wrote: the objects made or changed, so the card can open the event (`Open`). */
  result: { kind: string; objects: Array<{ collection: string; id: string }>; /** An invitation's answer: accepted, tentative or declined. */ answer?: string } | null;
  drift: { copiedAt: string } | null;
  supersededBy: string | null;
}

/** An event made from one of a thread's mails, as the caller sees it (its X-HARBOUR-SOURCE is the mail's Message-ID). */
export interface MailEvent {
  collection: string;
  object: string;
  title: string;
  /** RFC 3339 with the household's offset; an all-day event starts at midnight. */
  start: string;
  end: string;
  allDay: boolean;
}

export interface ThreadDetail {
  thread: ThreadRow;
  messages: MessageRow[];
  findings: Finding[];
  /** The events made from the thread's mails: the lines under its header and the Open of an added finding. */
  events: MailEvent[];
  /** What Compass wrote about the thread; absent when nothing. */
  ai?: ThreadAi;
}

/** What a message offers for leaving its list: `oneClick` when Harbour may call the list itself (a verified DKIM signature covers both headers), else a link to open or a mailto that becomes a draft. */
export interface Unsubscribe {
  oneClick: boolean;
  http: string;
  mailto: string;
}

export interface MessageBody {
  id: string;
  format: 'html' | 'text';
  /** A whole document for a sandboxed frame (the server's CSP, Literata, the theme's paper). */
  html: string;
  text: string;
  quoted: { folded: boolean };
  images: { remote: number; blocked: boolean; sender: string };
  trackers: { pixels: number; links: number };
  attachments: Attachment[];
  cached: boolean;
  /** How to leave the sender's list, or null when the mail offers none. */
  unsubscribe: Unsubscribe | null;
  /** The server's estimate of the document's height in CSS pixels at a 680 px column. */
  height: number;
  truncated: boolean;
  /** The HTML sets its own colours: in the dark theme it is inverted, and the reader offers the original colours. */
  designed?: boolean;
}

export interface SearchHit {
  thread: string;
  message: string;
  subject: string;
  from: { name: string; address: string };
  date: string;
  snippet: string;
  where: string[];
  hasAttachments: boolean;
}

export interface SearchAnswer {
  hits: SearchHit[];
  provider: 'done' | 'partial' | 'failed';
}

export interface MailRule {
  id: string;
  owner: string;
  account: string;
  order: number;
  name: string;
  /** A built-in rule (`updates`: automated and bulk mail; `family`: the retired family senders rule, listed only once a person gave it a folder), or empty for the person's own. */
  builtin: '' | 'updates' | 'family';
  match: { from: string[]; listId: string; subject: string; automated: boolean; family: boolean };
  /** `chip` `inbox` keeps mail in the Inbox (no later rule puts it under Updates); empty when the rule only moves mail. `to` moves it to Spam or Trash (Block sender is a rule `to` spam). */
  action: { chip: '' | ChipFilter; folder: string; to: '' | 'spam' | 'trash' };
  enabled: boolean;
}

/** The text a "Copied for Drift" action puts on the clipboard, and where Drift is. */
export interface DriftCopy {
  text: string;
  url: string;
}

/** What one request does to several threads (`POST /api/mail/threads/bulk`). */
export type BulkChange =
  | { action: 'archive' | 'unarchive' | 'trash' | 'spam' }
  | { action: 'move'; folder: string }
  | { action: 'move'; to: 'inbox' }
  | { action: 'flags'; seen?: boolean; flagged?: boolean }
  | { action: 'chip'; chip: ChipFilter; always?: boolean }
  | { action: 'snooze'; until: string | null }
  | { action: 'home' };

/** The answer: the threads the change reached and the ones it did not, each with the words to show. */
export interface BulkAnswer {
  done: string[];
  failed: Array<{ id: string; error: string }>;
  /** The moves to the Home mailbox that were made, each with the token that undoes it. */
  home: HomeMove[];
}

/** A thread moved to the Home mailbox: how many messages went and the token for Undo. */
export interface HomeMove {
  thread: string;
  moved: number;
  undo: string;
}

/** A "Remind me if no reply" waiting for its time (`GET /api/mail/reminders`). */
export interface Reminder {
  id: string;
  /** When Harbour looks for a reply (ISO with the household offset). */
  due: string;
  thread: ThreadRow;
}
