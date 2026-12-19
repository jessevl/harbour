/**
 * @file contactsServer.ts
 * @description An in-memory stand-in for the contacts API of docs/api/contacts.md: the Family book and Only mine with their folders, a few homes (the de Vries, Bakker and El Alaoui homes), people, a duplicate pair, changes with positions and `removed`, cards and homes from JSON, folder moves, merge, Coming up, With us and a paste-to-parse that knows the seed's message. It is only reached through the fixtures switch (mode.ts), as its own chunk; the real server replaces it in wave 2.
 * Used by: contactsApi, behind `fixtureMode()`.
 */
import type { BookChanges, Card } from '../davTypes';
import type { CardInput, ComingUp, ContactBook, DuplicateGroup, HomeInput, HomeResult, ImportResult, MemberRole, ParseResult, ParseSpan, WithUs } from '../contactsTypes';
import type { Person } from '../types';

const FAMILY = 'bk-family';
const MINE = 'bk-mine';
const FOLDERS: Array<{ id: string; book: string; name: string; icon: string }> = [
  { id: 'f-household', book: FAMILY, name: 'Our household', icon: 'family' },
  { id: 'f-relatives', book: FAMILY, name: 'Relatives', icon: 'folder' },
  { id: 'f-school', book: FAMILY, name: 'School and friends', icon: 'folder' },
  { id: 'f-clubs', book: FAMILY, name: 'Clubs', icon: 'folder' },
  { id: 'f-services', book: FAMILY, name: 'Home services', icon: 'folder' },
  { id: 'f-work', book: MINE, name: 'Work', icon: 'work' },
  { id: 'f-else', book: MINE, name: 'Everyone else', icon: 'contacts' },
];

interface Entry {
  card: Card;
  m: number;
}

interface State {
  entries: Map<string, Entry>;
  removed: Array<{ book: string; id: string; m: number }>;
  dismissed: Set<string>;
  modseq: number;
  next: number;
  people: Person[];
}

let state: State | null = null;

const DAY = 86_400_000;
const isoDay = (offset: number, year?: number) => {
  const d = new Date(Date.now() + offset * DAY);
  return `${year ?? d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}-${String(d.getUTCDate()).padStart(2, '0')}`;
};

function nameOf(full: string): Card['name'] {
  const parts = full.split(' ');
  return parts.length > 1 ? { full, given: parts[0] ?? '', family: parts.slice(1).join(' ') } : { full };
}

type Seed = Partial<Card> & { name?: Card['name'] };

function build(people: Person[]): State {
  const s: State = { entries: new Map(), removed: [], dismissed: new Set(), modseq: 240, next: 1, people };
  const put = (id: string, book: string, folder: string, rest: Seed & { name: Card['name'] }): void => {
    s.modseq += 1;
    s.entries.set(id, { m: s.modseq, card: { id, book, folder, href: `${id}.vcf`, uid: `urn:uuid:${id}`, etag: `"e-${id}-1"`, version: '4.0', homes: [], updated: '2026-11-08 09:00:00.000Z', kind: 'individual', ...rest } });
  };
  const person = (id: string, book: string, folder: string, full: string, rest: Seed = {}) => put(id, book, folder, { ...rest, name: nameOf(full) });
  const org = (id: string, folder: string, full: string, rest: Seed = {}) => put(id, FAMILY, folder, { ...rest, kind: 'org', name: { full } });
  const home = (id: string, folder: string, full: string, members: Array<[string, MemberRole]>, rest: Seed = {}) => {
    put(id, FAMILY, folder, { ...rest, kind: 'group', name: { full }, members: members.map(([m, role]) => ({ card: `urn:uuid:${m}`, id: m, role })) });
    for (const [m] of members) {
      const entry = s.entries.get(m);
      if (entry) entry.card = { ...entry.card, homes: [...entry.card.homes, id] };
    }
  };
  for (const p of people) person(`c-${p.id}`, FAMILY, 'f-household', p.name, { user: p.id, ...(p.birthDate ? { birthday: p.birthDate } : {}) });
  person('c-hans', FAMILY, 'f-relatives', 'Opa Hans', { phones: [{ value: '+31612340001', types: ['cell'] }], birthday: isoDay(6, 1952), notes: 'Likes the window seat.' });
  person('c-rie', FAMILY, 'f-relatives', 'Oma Rie', { phones: [{ value: '+31612340002', types: ['cell'] }], birthday: '1955-03-02' });
  person('c-wil', FAMILY, 'f-school', 'Wil de Vries', { phones: [{ value: '+31612345601', types: ['cell'] }], emails: [{ value: 'wil@example.org' }] });
  person('c-silke', FAMILY, 'f-school', 'Silke de Vries', { phones: [{ value: '+31612345602', types: ['cell'] }] });
  person('c-linde', FAMILY, 'f-school', 'Linde de Vries', { birthday: isoDay(30, 2017) });
  home('h-vries', 'f-school', 'The de Vries home', [['c-wil', 'parent'], ['c-silke', 'parent'], ['c-linde', 'child']], {
    addresses: [{ street: 'Kerkstraat 3', locality: 'Breda', postcode: '4811 AB' }],
    knowsVia: [{ person: people[2]?.id ?? '', how: 'same class as Linde' }],
    notes: 'Linde loves drawing. Ring the side door, the front bell is broken.',
  });
  person('c-koos', FAMILY, 'f-school', 'Koos Bakker', { phones: [{ value: '+31612345611', types: ['cell'] }], emails: [{ value: 'koos@example.org' }] });
  person('c-amber', FAMILY, 'f-school', 'Amber Bakker', { phones: [{ value: '+31612345612', types: ['cell'] }] });
  person('c-faas', FAMILY, 'f-school', 'Faas Bakker', { birthday: '2018-08-21' });
  home('h-bakker', 'f-school', 'The Bakker home', [['c-koos', 'parent'], ['c-amber', 'parent'], ['c-faas', 'child']], {
    addresses: [{ street: 'Molenlaan 8', locality: 'Breda', postcode: '2612 CD' }],
    knowsVia: [{ person: people[3]?.id ?? '', how: 'football' }],
  });
  person('c-idris', FAMILY, 'f-school', 'Idris El Alaoui', { birthday: '2017-05-11' });
  person('c-yusuf', FAMILY, 'f-school', 'Yusuf El Alaoui', { phones: [{ value: '+31612345621', types: ['cell'] }] });
  home('h-alaoui', 'f-school', 'The El Alaoui home', [['c-yusuf', 'parent'], ['c-idris', 'child']], { addresses: [{ street: 'Stationsweg 41', locality: 'Breda' }] });
  org('c-school', 'f-school', 'De Rozenhoek school', { org: 'De Rozenhoek', title: 'Office · group 5 and group 3', phones: [{ value: '+31152100000', types: ['work'] }] });
  person('c-eva', FAMILY, 'f-school', 'Eva Smit', { title: 'Babysitter', phones: [{ value: '+31612345631', types: ['cell'] }] });
  person('c-rolf', FAMILY, 'f-school', 'Rolf Visser', { title: 'Group 5 teacher' });
  person('c-tara', FAMILY, 'f-school', 'Tara Jansen', { title: 'Swimming coach' });
  org('c-parkland', 'f-clubs', 'VV Parkland', { title: 'Football club' });
  org('c-golf', 'f-clubs', 'Zwemclub De Golf', { title: 'Swimming club' });
  org('c-bos', 'f-services', 'Loodgieter Bos', { title: 'Plumber', phones: [{ value: '+31152100099', types: ['work'] }] });
  person('c-lars', MINE, 'f-work', 'Lars Meijer', { title: 'Colleague', emails: [{ value: 'lars@work.example' }] });
  person('c-wil2', MINE, 'f-else', 'W. de Vries', { emails: [{ value: 'Wil@example.org ' }] });
  person('c-taxi', MINE, 'f-else', 'Taxi Breda', { phones: [{ value: '+31152100111', types: ['work'] }] });
  return s;
}

/** Names the household's people, so the Our household cards point at them. Call before the first request. */
export function setContactPeople(people: Person[]): void {
  if (state && state.people.map((p) => p.id).join(',') === people.map((p) => p.id).join(',')) return;
  state = build(people);
}

function current(): State {
  if (!state) state = build([]);
  return state;
}

const bump = (s: State) => (s.modseq += 1);
const cardOf = (id: string): Card => {
  const entry = current().entries.get(id);
  if (!entry) throw Object.assign(new Error('Not found'), { status: 404 });
  return entry.card;
};

function store(s: State, card: Card): Card {
  const m = bump(s);
  const next = { ...card, etag: `"e-${card.id}-${m}"`, updated: new Date().toISOString() };
  s.entries.set(card.id, { card: next, m });
  return next;
}

const counts = (list: Card[]) => ({ people: list.filter((c) => c.kind !== 'group').length, homes: list.filter((c) => c.kind === 'group').length });

export function books(): ContactBook[] {
  const s = current();
  const defs: Array<[string, string, string, boolean]> = [[FAMILY, 'family-book', 'Family book', true], [MINE, 'contacts', 'Only mine', false]];
  return defs.map(([id, slug, name, family]) => {
    const cards = [...s.entries.values()].map((e) => e.card).filter((c) => c.book === id);
    const folders = FOLDERS.filter((f) => f.book === id).map((f, order) => ({ id: f.id, name: f.name, icon: f.icon, order, ...counts(cards.filter((c) => c.folder === f.id)) }));
    return { id, slug, name, family, readOnly: false, modseq: s.modseq, ruleEpoch: 1, davPath: `/dav/addressbooks/x/${slug}/`, counts: { ...counts(cards), unfiled: cards.filter((c) => c.folder === '').length }, folders };
  });
}

export function changes(book: string, since: string): BookChanges {
  const s = current();
  const [m, epoch] = since.split('.');
  const from = Number(m);
  const reset = since === '' || epoch !== '1' || Number.isNaN(from);
  const upserts = [...s.entries.values()].filter((e) => e.card.book === book && (reset || e.m > from)).map((e) => e.card);
  const removed = reset ? [] : s.removed.filter((r) => r.book === book && r.m > from).map((r) => r.id);
  return { book, modseq: s.modseq, ruleEpoch: 1, reset, upserts, removed };
}

export function card(id: string): Card {
  return cardOf(id);
}

function fresh(s: State, book: string, folder: string, input: CardInput, kind: Card['kind']): Card {
  const id = `c-fx${s.next++}`;
  if (!input.name || input.name.full === '') throw Object.assign(new Error('A card needs a name'), { status: 400 });
  const created: Card = { ...input, id, book, folder, href: `${id}.vcf`, uid: `urn:uuid:${id}`, etag: '"e"', version: '4.0', homes: [], updated: '', kind, name: input.name };
  return store(s, created);
}

export function createCard(book: string, folder: string | undefined, input: CardInput): Card {
  return fresh(current(), book, folder ?? '', input, input.kind ?? 'individual');
}

export function createHome(body: HomeInput): HomeResult {
  const s = current();
  const members = body.members.map((m) => ('card' in m ? { card: fresh(s, body.book, body.folder ?? '', m.card, 'individual'), role: m.role } : { card: cardOf(m.id), role: m.role }));
  const home = fresh(s, body.book, body.folder ?? '', { ...body.home, members: members.map((m) => ({ card: m.card.uid, id: m.card.id, role: m.role })) }, 'group');
  const linked = members.map((m) => store(s, { ...cardOf(m.card.id), homes: [...cardOf(m.card.id).homes, home.id] }));
  return { home, members: linked };
}

export function patchCard(id: string, changesBy: Record<string, { from: unknown; to: unknown }> | undefined, folder: string | undefined): { card: Card; conflicts: string[] } {
  const s = current();
  const next: Record<string, unknown> = { ...cardOf(id) };
  const conflicts: string[] = [];
  for (const [field, change] of Object.entries(changesBy ?? {})) {
    if (JSON.stringify(next[field] ?? null) !== JSON.stringify(change.from ?? null)) conflicts.push(field);
    next[field] = change.to;
  }
  if (folder !== undefined) next.folder = folder;
  return { card: store(s, next as unknown as Card), conflicts };
}

export function deleteCard(id: string, withMembers: boolean): void {
  const s = current();
  const existing = cardOf(id);
  const doomed = new Set([id]);
  if (withMembers) for (const m of existing.members ?? []) if (m.id && cardOf(m.id).homes.every((h) => h === id)) doomed.add(m.id);
  for (const gone of doomed) {
    const entry = s.entries.get(gone);
    if (!entry) continue;
    s.entries.delete(gone);
    s.removed.push({ book: entry.card.book, id: gone, m: bump(s) });
  }
  // A deleted person leaves the homes that listed them.
  for (const e of [...s.entries.values()]) {
    if (e.card.members?.some((m) => m.id && doomed.has(m.id))) store(s, { ...e.card, members: e.card.members.filter((m) => !(m.id && doomed.has(m.id))) });
  }
}

const emailKey = (v: string) => v.trim().toLowerCase();
const phoneKey = (v: string) => {
  const digits = v.replace(/[^\d+]/g, '');
  if (digits.replace(/\D/g, '').length < 8) return '';
  return digits.startsWith('00') ? `+${digits.slice(2)}` : digits.startsWith('0') ? `+31${digits.slice(1)}` : digits;
};

export function duplicates(): DuplicateGroup[] {
  const s = current();
  const byKey = new Map<string, { kind: 'email' | 'phone'; value: string; cards: string[] }>();
  for (const { card: c } of s.entries.values()) {
    if (c.kind === 'group') continue;
    const keys = [...(c.emails ?? []).map((e) => ({ kind: 'email' as const, value: emailKey(e.value) })), ...(c.phones ?? []).map((p) => ({ kind: 'phone' as const, value: phoneKey(p.value) }))].filter((k) => k.value !== '');
    for (const k of keys) {
      const entry = byKey.get(`${k.kind}:${k.value}`) ?? { ...k, cards: [] };
      if (!entry.cards.includes(c.id)) entry.cards.push(c.id);
      byKey.set(`${k.kind}:${k.value}`, entry);
    }
  }
  return [...byKey.values()].filter((e) => e.cards.length > 1 && !s.dismissed.has([...e.cards].sort().join('|'))).map((e) => ({ keys: [{ kind: e.kind, value: e.value }], cards: e.cards }));
}

export function dismiss(cards: string[]): void {
  current().dismissed.add([...cards].sort().join('|'));
}

export function merge(keep: string, drop: string, etags: { keep: string; drop: string }): Card {
  const s = current();
  const a = cardOf(keep);
  const b = cardOf(drop);
  if (a.etag !== etags.keep || b.etag !== etags.drop) throw Object.assign(new Error('Changed elsewhere'), { status: 412 });
  const haveMail = new Set((a.emails ?? []).map((e) => emailKey(e.value)));
  const havePhone = new Set((a.phones ?? []).map((p) => phoneKey(p.value)));
  const notes = a.notes && b.notes ? `${a.notes}\n${b.notes}` : (a.notes ?? b.notes);
  const merged: Card = {
    ...a,
    emails: [...(a.emails ?? []), ...(b.emails ?? []).filter((e) => !haveMail.has(emailKey(e.value)))].map((e) => ({ ...e, value: e.value.trim() })),
    phones: [...(a.phones ?? []), ...(b.phones ?? []).filter((p) => !havePhone.has(phoneKey(p.value)))],
    ...(a.birthday || !b.birthday ? {} : { birthday: b.birthday }),
    ...(notes ? { notes } : {}),
  };
  const kept = store(s, merged);
  deleteCard(drop, false);
  return kept;
}

export function comingUp(weeks: number): ComingUp[] {
  const s = current();
  const start = Date.parse(`${isoDay(0)}T00:00:00Z`);
  const thisYear = new Date(start).getUTCFullYear();
  const out: ComingUp[] = [];
  for (const { card: c } of s.entries.values()) {
    if (!c.birthday || c.kind === 'group') continue;
    const [y, mo, d] = c.birthday.replace(/^--/, '0000-').split('-').map(Number);
    if (!mo || !d) continue;
    for (const year of [thisYear, thisYear + 1]) {
      const at = Date.UTC(year, mo - 1, d);
      if (at < start || at >= start + weeks * 7 * DAY) continue;
      out.push({ card: c.id, book: c.book, name: c.name.full, shortName: c.name.given ?? c.name.full, date: new Date(at).toISOString().slice(0, 10), turns: y && y > 0 ? year - y : null, user: c.user ?? '' });
    }
  }
  return out.sort((a, b) => a.date.localeCompare(b.date));
}

export function withUs(id: string): WithUs {
  cardOf(id);
  return { instances: [], mail: [] };
}

const SPAN_PATTERNS: Array<[ParseSpan['field'], RegExp]> = [
  ['email', /[\w.+-]+@[\w-]+(?:\.[\w-]+)+/],
  ['phone', /(?:\+|00)?\d[\d ()-]{7,}\d/],
  ['address', /[A-Z][a-z]+(?:straat|laan|weg|plein|gracht)\s\d+[a-z]?(?:,\s*[A-Z][a-z]+)?/],
  ['relation', /\b[A-Z][a-z]+(?:’s|'s)\s(?:mum|mom|dad|mother|father)\b/],
];

/** Reads the seed's kind of message: a name, "Yara's mum", a number, an address and an e-mail address. */
export function parse(text: string): ParseResult {
  const s = current();
  if (text.trim() === '') return { kind: 'none', knowsVia: [], spans: [], matches: [] };
  const spans: ParseSpan[] = [];
  for (const [field, pattern] of SPAN_PATTERNS) {
    const found = pattern.exec(text);
    if (found) spans.push({ field, start: found.index, end: found.index + found[0].length, text: found[0] });
  }
  const nameMatch = /[A-Z][a-zé]+(?:\s[A-Z][a-zé]+){1,2}/.exec(text);
  if (nameMatch) spans.push({ field: 'name', start: nameMatch.index, end: nameMatch.index + nameMatch[0].length, text: nameMatch[0] });
  const pick = (field: ParseSpan['field']) => spans.find((x) => x.field === field)?.text;
  const email = pick('email');
  const phone = pick('phone');
  const full = pick('name') ?? text.trim().split('\n')[0] ?? '';
  const place = pick('address')?.split(',').map((x) => x.trim());
  const address = place ? { street: place[0] ?? '', locality: place[1] ?? '' } : undefined;
  const card: CardInput = { name: nameOf(full), ...(phone ? { phones: [{ value: phoneKey(phone) || phone, types: ['cell'] }] } : {}), ...(email ? { emails: [{ value: email }] } : {}) };
  const relation = /([A-Z][a-z]+)(?:’s|'s)\s(?:mum|mom|dad|mother|father)/.exec(text);
  const knowsVia = /egeltjes/i.test(text) && s.people[4] ? [{ person: s.people[4].id, how: 'both in Egeltjes' }] : [];
  const keys = new Set([email ? emailKey(email) : ''].filter(Boolean));
  const matches = [...s.entries.values()].filter((e) => (e.card.emails ?? []).some((x) => keys.has(emailKey(x.value)))).map((e) => e.card.id);
  const family = full.split(' ').slice(-1)[0] ?? '';
  if (relation) {
    return {
      kind: 'home',
      home: { kind: 'group', name: { full: `The ${family} home` }, ...(address ? { addresses: [address] } : {}) },
      members: [{ card, role: 'parent' }, { card: { name: nameOf(`${relation[1] ?? ''} ${family}`) }, role: 'child' }],
      knowsVia,
      spans,
      matches,
    };
  }
  return { kind: 'person', card: { ...card, ...(address ? { addresses: [address] } : {}) }, knowsVia, spans, matches };
}

export async function importCards(file: File, book: string, folder: string | undefined): Promise<ImportResult> {
  const text = await file.text();
  const fromCards = text.match(/^FN:(.+)$/gm)?.map((l) => l.slice(3).trim());
  const names = fromCards ?? text.split('\n').slice(1).map((l) => l.split(',')[0]?.trim() ?? '').filter(Boolean);
  const s = current();
  for (const name of names) fresh(s, book, folder ?? '', { name: nameOf(name) }, 'individual');
  return { added: names.length, merged: 0, skipped: 0, failed: [] };
}
