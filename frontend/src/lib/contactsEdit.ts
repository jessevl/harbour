/**
 * @file contactsEdit.ts
 * @description The Edit card form of Contacts as data, and the pure steps around it: filling the form from a card, the per-field changes (`{from, to}`) it makes against that card, those changes laid over the device's copy so the card follows at once, and the checks that stop a save. Rows keep the whole stored object they came from (`base`), so a type, a preference or a label the form does not show is sent back unchanged and the server keeps the card's other lines.
 * Used by: the contacts card editor and its queue operation, and the New contact form (its phone and e-mail rows).
 */
import type { Card, FieldChange } from '@/api/davTypes';

export interface TypedRow {
  key: string;
  /** The stored row this one came from (empty for a new row). */
  base: { value?: string; types?: string[]; pref?: boolean };
  value: string;
  types: string[];
}

export interface AddressRow {
  key: string;
  base: Record<string, unknown>;
  street: string;
  postcode: string;
  locality: string;
  region: string;
  country: string;
}

export interface TextRow {
  key: string;
  value: string;
}

export interface MemberRow {
  card: string;
  id: string | null;
  role: string;
}

export interface EditForm {
  full: string;
  given: string;
  family: string;
  prefix: string;
  suffix: string;
  nickname: string;
  org: string;
  title: string;
  phones: TypedRow[];
  emails: TypedRow[];
  addresses: AddressRow[];
  birthday: string;
  notes: string;
  urls: TextRow[];
  knowsVia: Array<{ person: string; how: string }>;
  members: MemberRow[];
}

let counter = 0;
export const rowKey = (): string => `r${(counter += 1)}`;

const ADDRESS_PARTS = ['street', 'postcode', 'locality', 'region', 'country'] as const;
const text = (value: unknown): string => (typeof value === 'string' ? value : '');

export function emptyAddress(): AddressRow {
  return { key: rowKey(), base: {}, street: '', postcode: '', locality: '', region: '', country: '' };
}

/** A card's phones or e-mail addresses as form rows, each keeping the stored row it came from. */
export function typedRows(rows: Card['phones']): TypedRow[] {
  return (rows ?? []).map((r) => ({ key: rowKey(), base: r, value: r.value, types: r.types ?? [] }));
}

export function formFromCard(card: Card): EditForm {
  return {
    full: card.name.full,
    given: card.name.given ?? '',
    family: card.name.family ?? '',
    prefix: card.name.prefix ?? '',
    suffix: card.name.suffix ?? '',
    nickname: card.nickname ?? '',
    org: card.org ?? '',
    title: card.title ?? '',
    phones: typedRows(card.phones),
    emails: typedRows(card.emails),
    addresses: (card.addresses ?? []).map((a) => ({ key: rowKey(), base: a, street: text(a.street), postcode: text(a.postcode), locality: text(a.locality), region: text(a.region), country: text(a.country) })),
    birthday: card.birthday ?? '',
    notes: card.notes ?? '',
    urls: (card.urls ?? []).map((value) => ({ key: rowKey(), value })),
    knowsVia: (card.knowsVia ?? []).map((k) => ({ ...k })),
    members: (card.members ?? []).map((m) => ({ ...m })),
  };
}

/** "Prof. Fatima Benali Jr.": the display name the parts make. */
export function composeName(form: Pick<EditForm, 'prefix' | 'given' | 'family' | 'suffix'>): string {
  return [form.prefix, form.given, form.family, form.suffix].map((p) => p.trim()).filter(Boolean).join(' ');
}

function nameOf(source: { full: string; given?: string; family?: string; prefix?: string; suffix?: string }): Card['name'] {
  const out: Card['name'] = { full: source.full.trim() };
  for (const part of ['given', 'family', 'prefix', 'suffix'] as const) {
    const value = (source[part] ?? '').trim();
    if (value !== '') out[part] = value;
  }
  return out;
}

/** Form rows as the card stores them: blank rows dropped, the kind as `types`, the rest of the stored row kept. */
export function typedOut(rows: TypedRow[]): NonNullable<Card['phones']> {
  return rows
    .filter((r) => r.value.trim() !== '')
    .map((r) => {
      const types = r.types.length > 0 ? { types: r.types } : {};
      const rest = { ...r.base };
      delete rest.types;
      return { ...rest, value: r.value.trim(), ...types };
    });
}

function addressesOut(rows: AddressRow[]): Array<Record<string, unknown>> {
  return rows
    .filter((r) => ADDRESS_PARTS.some((p) => r[p].trim() !== ''))
    .map((r) => ({ ...r.base, ...Object.fromEntries(ADDRESS_PARTS.filter((p) => r[p].trim() !== '' || p in r.base).map((p) => [p, r[p].trim()])) }));
}

/** JSON with the keys of every object in order, so two rows with the same content compare equal. */
function canonical(value: unknown): string {
  return JSON.stringify(value, (_key, v: unknown) => (v && typeof v === 'object' && !Array.isArray(v) ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => (a < b ? -1 : 1))) : v));
}
const same = (a: unknown, b: unknown): boolean => canonical(a) === canonical(b);

/** The fields the form changes, each with the value the card had and the new one (the contract of `PATCH /api/contacts/cards/{id}`). */
export function changesFromForm(card: Card, form: EditForm): Record<string, FieldChange> {
  const changes: Record<string, FieldChange> = {};
  const set = (field: string, from: unknown, to: unknown) => {
    if (!same(from, to)) changes[field] = { from, to };
  };
  set('name', nameOf(card.name), nameOf(form));
  set('nickname', card.nickname ?? '', form.nickname.trim());
  set('org', card.org ?? '', form.org.trim());
  set('title', card.title ?? '', form.title.trim());
  set('phones', card.phones ?? [], typedOut(form.phones));
  set('emails', card.emails ?? [], typedOut(form.emails));
  set('addresses', card.addresses ?? [], addressesOut(form.addresses));
  set('birthday', card.birthday ?? '', form.birthday.trim());
  set('notes', card.notes ?? '', form.notes.trim());
  set('urls', card.urls ?? [], form.urls.map((u) => u.value.trim()).filter(Boolean));
  set('knowsVia', card.knowsVia ?? [], form.knowsVia.filter((k) => k.how.trim() !== '').map((k) => ({ ...k, how: k.how.trim() })));
  set('members', card.members ?? [], form.members);
  return changes;
}

/** The card as it will be once the server has taken the changes: what the device shows meanwhile. */
export function applyChanges(card: Card, changes: Record<string, FieldChange>): Card {
  const next: Record<string, unknown> = { ...card };
  for (const [field, change] of Object.entries(changes)) {
    if (change.to === '' || (Array.isArray(change.to) && change.to.length === 0)) delete next[field];
    else next[field] = change.to;
  }
  return next as unknown as Card;
}

const BIRTHDAY = /^(\d{4}-\d{2}-\d{2}|--\d{2}-\d{2})$/;

/** What stops a save, or null. */
export function editProblem(form: EditForm): string | null {
  if (form.full.trim() === '') return 'A card needs a name.';
  if (form.birthday.trim() !== '' && !BIRTHDAY.test(form.birthday.trim())) return 'Write the birthday as 2018-12-02, or --12-02 without a year.';
  return null;
}
