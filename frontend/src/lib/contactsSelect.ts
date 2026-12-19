/**
 * @file contactsSelect.ts
 * @description The contacts lists as pure functions over the cards the device holds: how many people and homes each folder has (the pane's counts are worked out on the device, so they follow an edit at once), which cards a view shows and which of them are rows (a member shows under their home), who sees a book in words, the All / Homes / People filter, search and sort, the lines under a home and a person in the list, and the Coming up sentence ("Opa turns 74 on Sunday. Linde turns 9 on 2 December.").
 * Used by: the contacts store and the contacts screens.
 */
import type { Birthday, Card } from '@/api/davTypes';

export type KindFilter = 'all' | 'homes' | 'people';
export type SortOrder = 'name' | 'name-desc' | 'recent';

export const SORT_LABELS: Record<SortOrder, string> = { name: 'Name · A to Z', 'name-desc': 'Name · Z to A', recent: 'Recently changed' };

export interface Counts {
  people: number;
  homes: number;
}

export const isHome = (card: Card): boolean => card.kind === 'group';

/** The count of people and homes in a list of cards. */
export function countOf(cards: readonly Card[]): Counts {
  return { people: cards.filter((c) => !isHome(c)).length, homes: cards.filter(isHome).length };
}

/** People and homes per folder of one book, and how many cards have no folder ("Not filed"). */
export function folderCounts(cards: readonly Card[], book: string): { folders: Map<string, Counts>; unfiled: number } {
  const folders = new Map<string, Counts>();
  let unfiled = 0;
  for (const card of cards) {
    if (card.book !== book) continue;
    if (card.folder === '') unfiled += 1;
    const entry = folders.get(card.folder) ?? { people: 0, homes: 0 };
    if (isHome(card)) entry.homes += 1;
    else entry.people += 1;
    folders.set(card.folder, entry);
  }
  return { folders, unfiled };
}

/** What a list shows: a folder of a book, a book's cards with no folder (`folder === ''`), or the whole book (`folder` undefined). */
export interface CardView {
  book: string;
  folder?: string;
}

export function inView(cards: readonly Card[], view: CardView): Card[] {
  return cards.filter((c) => c.book === view.book && (view.folder === undefined || c.folder === view.folder));
}

/** What a folder's list shows as rows: its homes, and the people who are not shown under one of those homes. The chips and the crumb count these, so the counts match the rows. */
export function listedOf(cards: readonly Card[]): Card[] {
  const homes = new Set(cards.filter(isHome).map((c) => c.id));
  return cards.filter((c) => isHome(c) || !c.homes.some((h) => homes.has(h)));
}

/** The status line's word for who sees a book: "Shared with the household" for the Family book, "Only you" for Only mine. */
export function sharedWords(book: { family: boolean } | undefined): string {
  return book && !book.family ? 'Only you' : 'Shared with the household';
}

export function byKind(cards: readonly Card[], filter: KindFilter): Card[] {
  if (filter === 'homes') return cards.filter(isHome);
  if (filter === 'people') return cards.filter((c) => !isHome(c));
  return [...cards];
}

const digits = (value: string) => value.replace(/\D/g, '');

/** Cards whose name, nickname, organisation, title, e-mail address or number contains every word of the query. */
export function searchCards(cards: readonly Card[], query: string): Card[] {
  const words = query.toLocaleLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [...cards];
  return cards.filter((card) => {
    const text = [card.name.full, card.nickname, card.org, card.title, ...(card.emails ?? []).map((e) => e.value)].join(' ').toLocaleLowerCase();
    const numbers = (card.phones ?? []).map((p) => digits(p.value)).join(' ');
    return words.every((word) => text.includes(word) || (digits(word).length >= 2 && numbers.includes(digits(word))));
  });
}

export function sortCards(cards: readonly Card[], order: SortOrder): Card[] {
  const name = (a: Card, b: Card) => a.name.full.toLocaleLowerCase().localeCompare(b.name.full.toLocaleLowerCase(), 'en');
  const copy = [...cards];
  if (order === 'name-desc') return copy.sort((a, b) => name(b, a));
  if (order === 'recent') return copy.sort((a, b) => b.updated.localeCompare(a.updated) || name(a, b));
  return copy.sort(name);
}

const first = (card: Card | undefined): string => card?.name.given ?? card?.name.full.split(' ')[0] ?? '';

/** "Knows us via" in a few words for the list: `same class as Linde` is a friend, anything else is said as it is. */
function viaWord(how: string): string {
  return /^same class/i.test(how) ? 'friend' : how;
}

/** The line under a home in the list: "Linde’s family · Nina’s friend". */
export function homeLine(home: Card, byId: ReadonlyMap<string, Card>, personName: (id: string) => string): string {
  const child = (home.members ?? []).find((m) => m.role === 'child' && m.id);
  const childName = first(child?.id ? byId.get(child.id) : undefined);
  const parts = [childName ? `${childName}’s family` : '', ...(home.knowsVia ?? []).map((k) => `${personName(k.person)}’s ${viaWord(k.how)}`)];
  return parts.filter((p) => !p.startsWith('’s')).join(' · ');
}

/** The line under a person or an organisation: their title, or their organisation. */
export function personLine(card: Card): string {
  return card.title ?? card.org ?? '';
}

const WEEKDAY = new Intl.DateTimeFormat('en-GB', { weekday: 'long', timeZone: 'UTC' });
const DAY_MONTH = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' });

/** "on Sunday" within the coming week, otherwise "on 2 December". */
export function birthdayWhen(date: string, today: string): string {
  const at = new Date(`${date}T00:00:00Z`);
  const days = Math.round((at.getTime() - new Date(`${today}T00:00:00Z`).getTime()) / 86_400_000);
  if (days === 0) return 'today';
  if (days === 1) return 'tomorrow';
  return days > 0 && days < 7 ? `on ${WEEKDAY.format(at)}` : `on ${DAY_MONTH.format(at)}`;
}

/** The sentences of Coming up, soonest first, at most `limit`. */
export function comingUpText(items: readonly Birthday[], today: string, limit = 2): string {
  return [...items]
    .sort((a, b) => a.date.localeCompare(b.date))
    .slice(0, limit)
    .map((b) => `${b.shortName} ${b.turns === null ? 'has a birthday' : `turns ${b.turns}`} ${birthdayWhen(b.date, today)}.`)
    .join(' ');
}

/** An address of a card on one line: "Kerkstraat 3, 4811 AB Breda". The card keeps its addresses as the server sent them. */
export function addressLine(card: Card): string {
  const a = card.addresses?.[0];
  if (!a) return '';
  const text = (key: string) => (typeof a[key] === 'string' ? (a[key] as string) : '');
  return [text('street'), [text('postcode'), text('locality')].filter(Boolean).join(' ')].filter(Boolean).join(', ');
}

/** The next birthday on or after `today` and the age it makes, or null for a card with no birthday (an unknown year gives `turns: null`). */
export function nextBirthday(birthday: string | undefined, today: string): { date: string; turns: number | null } | null {
  if (!birthday) return null;
  const [y, m, d] = birthday.replace(/^--/, '0000-').split('-').map(Number);
  if (!m || !d) return null;
  const year = Number(today.slice(0, 4));
  const make = (yr: number) => `${yr}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
  const date = make(year) >= today ? make(year) : make(year + 1);
  return { date, turns: y && y > 0 ? Number(date.slice(0, 4)) - y : null };
}

const SHORT_DAY = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
export const shortDate = (date: string): string => SHORT_DAY.format(new Date(`${date}T00:00:00Z`));

export const ROLE_LABELS: Record<string, string> = { parent: 'Parent', child: 'Child', sitter: 'Sitter', teacher: 'Teacher', other: 'Other' };
