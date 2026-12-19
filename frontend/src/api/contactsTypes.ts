/**
 * @file contactsTypes.ts
 * @description The shapes of docs/api/contacts.md beyond the card itself (which davTypes.ts holds for the sync layer): books with their folders and counts, Coming up, With us, duplicates, the answer of paste-to-parse, and import. Hand-written from the contract.
 * Used by: the contacts API and its fixtures, the contacts store and the contacts screens.
 */
import type { Birthday, Card, Instance } from './davTypes';

export interface ContactFolder {
  id: string;
  name: string;
  icon: string;
  order: number;
  people: number;
  homes: number;
}

export interface ContactBook {
  id: string;
  slug: string;
  name: string;
  family: boolean;
  readOnly: boolean;
  modseq: number;
  ruleEpoch: number;
  davPath: string;
  counts: { people: number; homes: number; unfiled: number };
  folders: ContactFolder[];
}

/** What a card sends on create or change: its modelled fields, none of the read-only ones. */
export type CardInput = Partial<Omit<Card, 'id' | 'book' | 'folder' | 'href' | 'uid' | 'etag' | 'version' | 'homes' | 'updated'>>;

export type MemberRole = 'parent' | 'child' | 'sitter' | 'teacher' | 'other';

export const MEMBER_ROLES: readonly MemberRole[] = ['parent', 'child', 'sitter', 'teacher', 'other'];

export type NewMember = { card: CardInput; role: MemberRole } | { id: string; role: MemberRole };

export interface HomeInput {
  book: string;
  folder?: string;
  home: CardInput;
  members: NewMember[];
}

export interface HomeResult {
  home: Card;
  members: Card[];
}

/** A birthday in the next weeks, as Coming up lists it. */
export type ComingUp = Birthday;

/** What With us shows for a card: up to five of the next 60 days' instances, and recent mail. */
export interface WithUs {
  instances: Instance[];
  mail: unknown[];
}

export interface DuplicateGroup {
  keys: Array<{ kind: 'email' | 'phone'; value: string }>;
  cards: string[];
}

export type SpanField = 'name' | 'phone' | 'email' | 'address' | 'relation' | 'knows';

/** A piece of the pasted text the server recognised: UTF-16 offsets, end exclusive. */
export interface ParseSpan {
  field: SpanField;
  start: number;
  end: number;
  text: string;
}

export interface ParseResult {
  kind: 'person' | 'home' | 'import' | 'none';
  /** A person: the card. */
  card?: CardInput;
  /** A home: the home and its members. */
  home?: CardInput;
  members?: Array<{ card: CardInput; role: MemberRole }>;
  knowsVia: Array<{ person: string; how: string }>;
  spans: ParseSpan[];
  /** Ids of existing cards that share an e-mail address or number with the result. */
  matches: string[];
}

export type OnDuplicate = 'skip' | 'add' | 'merge';

export interface ImportResult {
  added: number;
  merged: number;
  skipped: number;
  failed: Array<{ index: number; message: string }>;
}
