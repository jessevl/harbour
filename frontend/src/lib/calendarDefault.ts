/**
 * @file calendarDefault.ts
 * @description The one rule for which calendar a new event goes on, whichever way it is made (typed line, drag, full panel, phone sheet, a mail dropped on a day): the calendar the person named ("family calendar" in the line, the panel's switch), else the one they last created an event on, else their own. It does not look at who the event is for, so the same event is the same colour wherever it is made; the panel and the typed chip say which calendar it is going to.
 * Used by: createEvent (which also remembers the choice), the typed-line context, the drag page, the phone's new-event sheet and the mail drop's draft.
 */
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import type { WhenParse } from './when';

export type CalendarKind = 'family' | 'personal';

/** The calendar a creation path starts on when nobody has named one: the last used (kept on this device), else the person's own. */
export function defaultCalendar(last: CalendarKind | '' = useCalendarPrefs.getState().lastCalendar): CalendarKind {
  return last === 'family' ? 'family' : 'personal';
}

/** What a path creates on: the calendar named, else the default. */
export function calendarChoice(named: CalendarKind | null | undefined, last?: CalendarKind | ''): CalendarKind {
  return named ?? defaultCalendar(last);
}

/** The calendar a typed line goes on: the one it names ("family calendar"), else the default. The parser's own `calendar` also guesses Family for a line with other people in it (the vectors shared with the server pin that); that guess is not used. */
export function calendarOf(parse: Pick<WhenParse, 'spans' | 'calendar'>, last?: CalendarKind | ''): CalendarKind {
  return calendarChoice(parse.spans.some((span) => span.kind === 'calendar') ? parse.calendar : null, last);
}

/** The one name a calendar goes by wherever it is named (the panel's switch, the paste toast, the import list): the person's own is "Your calendar", whatever its stored name. */
export function calendarName(collection: { slug: string; name: string }): string {
  return collection.slug === 'personal' ? 'Your calendar' : collection.name;
}

/** The name of the calendar a creation path starts on, for its switch. */
export const CALENDAR_LABEL: Record<CalendarKind, string> = { family: 'Family', personal: 'Your calendar' };

/** A creation path's calendar as a whole name (the typed line's chip): the same words as the card's calendar line, "Your calendar" and "Family calendar". */
export function calendarKindName(kind: CalendarKind): string {
  return kind === 'family' ? 'Family calendar' : 'Your calendar';
}
