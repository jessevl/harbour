/**
 * @file calendarList.ts
 * @description The calendars of the pane's Calendars section as pure functions: which collections are listed for the viewer (their own, the Family calendar, other people's shared ones, connected and work calendars, feeds, birthdays; never the care plan, dinners or public holidays, which have their own switches), what kind each is (an icon name and a short kind word) and a short name. The kind is how the person thinks of the calendar, not how it is stored. Colour stays per person (Lanes and the People rule are untouched; a calendar switch only adds a second condition).
 * Used by: the calendar pane (CalendarList) and its tests.
 */
import { calendarName } from './calendarDefault';
import type { CalCollection } from '@/api/davTypes';

export type CalendarKind = 'yours' | 'family' | 'shared' | 'work' | 'connected' | 'feed' | 'birthdays';

export interface CalendarRow {
  collection: CalCollection;
  kind: CalendarKind;
  /** A LineIcon name. */
  icon: 'user' | 'family' | 'people' | 'lock' | 'cloud' | 'copylink' | 'heart';
  /** "Yours", "Family", "Work", "Feed"... a word after the name. */
  word: string;
  name: string;
}

const KINDS: Record<CalendarKind, Pick<CalendarRow, 'icon' | 'word'>> = {
  yours: { icon: 'user', word: 'Yours' },
  family: { icon: 'family', word: 'Family' },
  shared: { icon: 'people', word: 'Shared' },
  work: { icon: 'lock', word: 'Work' },
  connected: { icon: 'cloud', word: 'Connected' },
  feed: { icon: 'copylink', word: 'Feed' },
  birthdays: { icon: 'heart', word: 'Birthdays' },
};

export function kindOf(collection: CalCollection, me: string | null): CalendarKind {
  if (collection.computed === 'birthdays') return 'birthdays';
  if (collection.source === 'ics') return 'feed';
  if (collection.work) return 'work';
  if (collection.family) return 'family';
  if (collection.source !== 'local' && collection.source !== 'computed') return 'connected';
  return collection.owner === me ? 'yours' : 'shared';
}

/** Names longer than this are cut with an ellipsis in the row (the whole name stays in the title). */
export function shortName(name: string, max = 22): string {
  const text = name.trim();
  return text.length <= max ? text : `${text.slice(0, max - 1).trimEnd()}…`;
}

const ORDER: CalendarKind[] = ['yours', 'family', 'shared', 'work', 'connected', 'feed', 'birthdays'];

export function calendarRows(collections: readonly CalCollection[], me: string | null): CalendarRow[] {
  const rows = collections
    .filter((c) => c.kind === 'calendar' && (c.computed === '' || c.computed === 'birthdays') && c.level !== 'hidden')
    .map((collection): CalendarRow => {
      const kind = kindOf(collection, me);
      return { collection, kind, ...KINDS[kind], name: shortName(kind === 'yours' ? calendarName(collection) : collection.name) };
    });
  return rows.sort((a, b) => ORDER.indexOf(a.kind) - ORDER.indexOf(b.kind) || a.collection.order - b.collection.order);
}

/** Whether a calendar's events show: it is not switched off, and a work calendar also needs the Work calendars switch (which is private and starts off). */
export function calendarShown(row: CalendarRow, hidden: readonly string[], workOn: boolean): boolean {
  return !hidden.includes(row.collection.id) && (row.kind !== 'work' || workOn);
}

/** Whether the person may publish the calendar as a link: their own local calendar, or the Family calendar for an adult; never a feed, a connected or a computed one. */
export function canShareAsLink(row: CalendarRow, me: string | null, role: string | undefined): boolean {
  const c = row.collection;
  if (c.computed !== '' || (c.source !== 'local' && c.source !== '') || c.kind !== 'calendar') return false;
  if (c.owner === '') return role === 'adult';
  return c.owner === me && (role === 'adult' || role === 'kid');
}
