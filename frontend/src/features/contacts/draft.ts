/**
 * @file draft.ts
 * @description The New contact form as data, and the pure steps around it: a new card starts as a person with a phone and an e-mail field (each with its kind, as in the card editor); filling a draft from what paste-to-parse found (without overwriting a part the person has already edited); the name's parts, which the parse (or the name typed) fills and the person can correct, since a pasted "Benali Fatima" or "van der Berg" is easily split wrong; the label of the Create button ("Create the Benali home"); and building the request for `POST /api/contacts/cards` or `/homes` from the draft. Nothing is saved until the person creates it.
 * Used by: the New contact page and its tests.
 */
import type { CardInput, HomeInput, MemberRole, ParseResult } from '@/api/contactsTypes';
import { composeName, rowKey, typedOut, typedRows, type TypedRow } from '@/lib/contactsEdit';

export interface DraftMember {
  key: string;
  name: string;
  role: MemberRole;
  /** What parse found for them besides the name (numbers, addresses); kept as it came. */
  card: CardInput;
}

export interface Draft {
  mode: 'person' | 'home';
  name: string;
  /** A person's first and last name, from the parse or the name typed, as the person corrects them. */
  given: string;
  family: string;
  /** A person's phones and e-mail addresses, each with its kind. */
  phones: TypedRow[];
  emails: TypedRow[];
  members: DraftMember[];
  /** The address of a home, or of a person, on one line: "Kerkstraat 12, Breda". */
  address: string;
  knowsVia: Array<{ person: string; how: string }>;
  book: string;
  folder: string;
  /** Parts the person has typed in themselves; a later parse leaves them alone. */
  touched: { name: boolean; parts: boolean; phones: boolean; emails: boolean; members: boolean; address: boolean; knows: boolean };
}

export const NOTHING_TOUCHED = { name: false, parts: false, phones: false, emails: false, members: false, address: false, knows: false };

/** One empty row, so a person typed by hand has a field to type the number or address in. */
const oneRow = (): TypedRow[] => [{ key: rowKey(), base: {}, value: '', types: [] }];

export function emptyDraft(book: string, folder: string): Draft {
  return { mode: 'person', name: '', given: '', family: '', phones: oneRow(), emails: oneRow(), members: [], address: '', knowsVia: [], book, folder, touched: NOTHING_TOUCHED };
}

let counter = 0;
export const memberKey = (): string => `m${(counter += 1)}`;

/** First and last name from a whole name: the first word, and the rest. */
export function splitName(full: string): { given: string; family: string } {
  const words = full.trim().split(/\s+/).filter(Boolean);
  return words.length > 1 ? { given: words[0] ?? '', family: words.slice(1).join(' ') } : { given: words[0] ?? '', family: '' };
}

function addressText(card: CardInput | undefined): string {
  const a = card?.addresses?.[0];
  if (!a) return '';
  const text = (key: string) => (typeof a[key] === 'string' ? (a[key] as string) : '');
  return [text('street'), text('locality')].filter(Boolean).join(', ');
}

const rowsOr = (rows: CardInput['phones']): TypedRow[] => ((rows ?? []).length > 0 ? typedRows(rows) : oneRow());

/** What the parse found, laid over the draft where the person has not typed. */
export function applyParse(draft: Draft, result: ParseResult): Draft {
  if (result.kind === 'none' || result.kind === 'import') return draft;
  const home = result.kind === 'home';
  const members: DraftMember[] = home
    ? (result.members ?? []).map((m) => ({ key: memberKey(), name: m.card.name?.full ?? '', role: m.role, card: m.card }))
    : result.card
      ? [{ key: memberKey(), name: result.card.name?.full ?? '', role: 'other', card: result.card }]
      : [];
  const source = home ? result.home : result.card;
  const t = draft.touched;
  const name = t.name ? draft.name : (source?.name?.full ?? '');
  const parsed = source?.name;
  const parts = parsed?.given || parsed?.family ? { given: parsed.given ?? '', family: parsed.family ?? '' } : splitName(name);
  return {
    ...draft,
    mode: home ? 'home' : 'person',
    name,
    ...(t.parts ? {} : parts),
    phones: t.phones || home ? draft.phones : rowsOr(result.card?.phones),
    emails: t.emails || home ? draft.emails : rowsOr(result.card?.emails),
    members: t.members ? draft.members : members,
    address: t.address ? draft.address : addressText(source),
    knowsVia: t.knows ? draft.knowsVia : result.knowsVia,
  };
}

/** The name typed by hand: the parts follow it until the person corrects them. */
export function typeName(draft: Draft, name: string): Draft {
  return { ...draft, name, ...(draft.touched.parts ? {} : splitName(name)), touched: { ...draft.touched, name: true } };
}

/** A part corrected: the whole name follows while it still reads as the parts did. */
export function typePart(draft: Draft, patch: Partial<Pick<Draft, 'given' | 'family'>>): Draft {
  const next = { ...draft, ...patch, touched: { ...draft.touched, parts: true } };
  const before = composeName({ prefix: '', given: draft.given, family: draft.family, suffix: '' });
  const follows = draft.name.trim() === '' || draft.name.trim() === before;
  return follows ? { ...next, name: composeName({ prefix: '', given: next.given, family: next.family, suffix: '' }) } : next;
}

/** "Create the Benali home", "Create Fatima Benali", or just "Create" while there is no name. */
export function createLabel(draft: Draft): string {
  const name = draft.name.trim();
  if (name === '') return 'Create';
  return `Create ${draft.mode === 'home' ? name.replace(/^The /, 'the ') : name}`;
}

export function canCreate(draft: Draft): boolean {
  return draft.name.trim() !== '' && (draft.mode === 'person' || draft.members.some((m) => m.name.trim() !== ''));
}

function nameOf(full: string): NonNullable<CardInput['name']> {
  const words = full.trim().split(/\s+/);
  return words.length > 1 ? { full: full.trim(), given: words[0] ?? '', family: words.slice(1).join(' ') } : { full: full.trim() };
}

/** A person's name with the parts as the form holds them. */
function personName(draft: Draft): NonNullable<CardInput['name']> {
  const given = draft.given.trim();
  const family = draft.family.trim();
  return { full: draft.name.trim(), ...(given ? { given } : {}), ...(family ? { family } : {}) };
}

function addressInput(text: string): CardInput['addresses'] {
  const [street = '', ...rest] = text.split(',').map((x) => x.trim());
  return text.trim() === '' ? undefined : [{ street, locality: rest.join(', ') }];
}

/** The card of a person, as `POST /api/contacts/cards` takes it: the parsed card with the form's name, numbers and addresses over it. */
export function buildCard(draft: Draft): CardInput {
  const base = { ...(draft.members[0]?.card ?? {}) };
  delete base.phones;
  delete base.emails;
  const addresses = addressInput(draft.address);
  const phones = typedOut(draft.phones);
  const emails = typedOut(draft.emails);
  return {
    ...base,
    kind: 'individual',
    name: personName(draft),
    ...(phones.length > 0 ? { phones } : {}),
    ...(emails.length > 0 ? { emails } : {}),
    ...(addresses ? { addresses } : {}),
    ...(draft.knowsVia.length > 0 ? { knowsVia: draft.knowsVia } : {}),
  };
}

/** The home and its new member cards, as `POST /api/contacts/homes` takes them. The address is held once, on the home. */
export function buildHome(draft: Draft): HomeInput {
  const addresses = addressInput(draft.address);
  return {
    book: draft.book,
    ...(draft.folder ? { folder: draft.folder } : {}),
    home: { kind: 'group', name: { full: draft.name.trim() }, ...(addresses ? { addresses } : {}), ...(draft.knowsVia.length > 0 ? { knowsVia: draft.knowsVia } : {}) },
    members: draft.members
      .filter((m) => m.name.trim() !== '')
      .map((m) => {
        const rest = { ...m.card };
        delete rest.addresses; // the address is held once, on the home
        return { card: { ...rest, kind: 'individual' as const, name: nameOf(m.name) }, role: m.role };
      }),
  };
}
