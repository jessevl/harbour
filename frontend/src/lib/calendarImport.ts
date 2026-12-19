/**
 * @file calendarImport.ts
 * @description The pure parts of Import a calendar file: which calendars a person may import into (their own local calendars, "Your calendar" first, and for an adult the Family calendar; never a feed, a connected or a computed calendar, as the server holds), and the words of the toast after an import ("Added 12 events", "Added 2 events, updated 1").
 * Used by: ui/ImportCalendarDialog.
 */
import { calendarName } from './calendarDefault';
import type { CalCollection } from '@/api/davTypes';

export interface ImportChoice {
  id: string;
  name: string;
}

/** The calendars a file may go into, the person's own calendar first. */
export function importChoices(collections: readonly CalCollection[], me: string, adult: boolean): ImportChoice[] {
  const usable = collections.filter((c) => c.kind === 'calendar' && c.component === 'VEVENT' && c.source === 'local' && c.computed === '' && !c.readOnly);
  const own = usable
    .filter((c) => c.owner === me)
    .sort((a, b) => Number(b.slug === 'personal') - Number(a.slug === 'personal') || a.order - b.order)
    .map((c) => ({ id: c.id, name: calendarName(c) }));
  const family = adult ? usable.filter((c) => c.owner === '' && c.slug === 'family').map((c) => ({ id: c.id, name: 'Family calendar' })) : [];
  return [...own, ...family];
}

const events = (n: number) => (n === 1 ? '1 event' : `${n} events`);

/** What the toast says after an import. */
export function importedWords(result: { added: number; updated: number }): string {
  if (result.added > 0 && result.updated > 0) return `Added ${events(result.added)}, updated ${result.updated}`;
  if (result.updated > 0) return `Updated ${events(result.updated)}`;
  return `Added ${events(result.added)}`;
}
