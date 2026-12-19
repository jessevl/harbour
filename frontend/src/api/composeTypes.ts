/**
 * @file composeTypes.ts
 * @description The shapes of docs/api/compose.md: a draft with its recipients (people and homes), the addresses to send from, what a recipient search finds, the answer of a send (what the Undo toast needs), the outbox rows and the free times. Hand-written, as the contract is.
 * Used by: composeApi, composeParse, the compose store and the compose screens.
 */

export interface Member {
  name: string;
  address: string;
  role: string;
}

/** A person (`address`, maybe a `card`) or a home (`home` set, `members` its adults with an address); a home expands when the message is built. */
export interface Recipient {
  name: string;
  address: string;
  card: string;
  home: string;
  members: Member[];
}

export type DraftKind = 'new' | 'reply' | 'reply-all' | 'forward';

export interface DraftAttachment {
  id: string;
  name: string;
  type: string;
  size: number;
  /** A picture written into the body (the HTML names it as cid:<id>); it is not listed as an attachment. */
  inline?: boolean;
}

export interface Draft {
  id: string;
  account: string;
  /** The address of `account` the mail is written from (an alias); empty or absent is the account's own address. */
  from?: string;
  thread: string;
  kind: DraftKind;
  to: Recipient[];
  cc: Recipient[];
  bcc: Recipient[];
  subject: string;
  /** The canonical HTML of the compose set (the formatting's truth) and the plain text read from it. */
  body: { text: string; html: string };
  attachments: DraftAttachment[];
  savedAt: string;
  providerSavedAt: string;
  /** Started and not edited yet: not in Drafts, not at the provider, removed when closed. */
  untouched?: boolean;
  version: number;
  /** Whose draft it is. In the Home mailbox the other adults see and finish it too; a personal account's draft is its writer's alone. */
  writer: string;
  /** Who made this version (empty for an older draft): the conflict notice names them. */
  savedBy: string;
  /** The reminder chosen while writing; it comes back when the draft opens again. */
  remind?: DraftRemind;
}

/** "Remind me if no reply" as the Send menu chose it, kept with the draft: a choice (`in`, with its id and label) or a picked time (`at`, with the words that say it). */
export type DraftRemind = { kind: 'in'; id: string; label: string } | { kind: 'at'; at: string; words: string };

/** What goes into `PUT /api/mail/drafts/{id}`: the editable fields and the version they were read at. */
export interface DraftInput {
  account: string;
  from?: string;
  to: Recipient[];
  cc: Recipient[];
  bcc: Recipient[];
  subject: string;
  body: { text: string; html: string };
  version: number;
}

export interface FromAddress {
  account: string;
  address: string;
  name: string;
  home: boolean;
  /** True for every address but the account's own: an alias or a provider identity. */
  alias: boolean;
}

/** A hit of `GET /api/mail/recipients`: a home with its members, or a person. */
export interface RecipientHit {
  kind: 'home' | 'person';
  home: string;
  name: string;
  address: string;
  card: string;
  members: Member[];
  homes: string[];
}

export interface SendResult {
  outbox: string;
  undoUntil: string;
  /** Set for Send later; null for a send with the 10 s Undo window. */
  sendAt: string | null;
}

export interface OutboxRow {
  id: string;
  account: string;
  /** The row's draft; empty when the message has none. */
  draft: string;
  subject: string;
  to: string[];
  sendAt: string | null;
  undoUntil: string;
  state: 'waiting' | 'sending' | 'failed';
  error: string;
}

export interface FreeSlot {
  start: string;
  end: string;
}

export interface FreeTimes {
  slots: FreeSlot[];
  text: string;
}

/** A person from `GET /api/mail/senders/unknown`. */
export interface UnknownSender {
  address: string;
  name: string;
  messages: number;
  last: string;
}

/** The mail cache's size and cap (admins). */
export interface CacheInfo {
  bytes: number;
  cap: number;
  messages: number;
  oldestUse: string;
}
