/**
 * @file entry.ts
 * @description Glue between the typed-entry parser (lib/when) and the calendar: the parser's context from the household, and a parse turned into the event fields the full panel sends (the server parses the line again, so this is also what the temporary instance shows).
 * Used by: the chip entry's host, the drag popover and the event panel.
 */
import type { CalCollection, EventFields, EventTime } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { nowInstant } from '@/lib/calendarDates';
import type { WhenContext, WhenParse } from '@/lib/when';

/** Everything the parser needs. Places come from the contacts book once it is on the device. */
export function whenContext(people: readonly Person[], me: string, tz: string, places: WhenContext['places'] = [], contacts: NonNullable<WhenContext['contacts']> = [], viewStart = ''): WhenContext {
  return {
    tz,
    now: nowInstant(tz),
    author: me,
    people: people.map((person) => ({ id: person.id, name: person.name, role: person.role, group: person.schoolGroup === '' ? null : person.schoolGroup.replace(/^group\s*/i, '') })),
    places,
    contacts,
    ...(viewStart ? { viewStart } : {}),
  };
}

const timeOf = (wall: string | null, tzid: string): EventTime | undefined => {
  if (!wall) return undefined;
  return wall.length === 10 ? { date: wall } : { dateTime: wall, tzid };
};

/** The event fields of a parse. Without a start the line is only a title so far. */
export function eventFromParse(parse: WhenParse): EventFields {
  const start = parse.allDay && parse.start ? { date: parse.start.slice(0, 10) } : timeOf(parse.start, parse.tzid);
  const end = parse.allDay ? undefined : timeOf(parse.end, parse.tzid);
  const rrule = parse.repeat ? `${parse.repeat.rrule}${parse.repeat.until ? `;UNTIL=${parse.repeat.until.replace(/-/g, '')}` : ''}` : undefined;
  return {
    summary: parse.title,
    ...(parse.for.length > 0 ? { for: parse.for } : {}),
    ...(parse.guests.length > 0 ? { attendees: parse.guests.map((g) => ({ email: g.email, ...(g.name ? { name: g.name } : {}), partstat: 'needs-action', role: 'req-participant' })) } : {}),
    ...(start ? { start } : {}),
    ...(end ? { end } : {}),
    ...(rrule ? { rrule } : {}),
    ...(parse.repeat?.termOnly ? { termOnly: true } : {}),
    ...(parse.place ? { location: parse.place.text, ...(parse.place.ref ? { place: parse.place.ref } : {}) } : {}),
  };
}

/** The calendar a parse names: the family space, or the signed-in person's own. */
export function collectionFor(kind: 'family' | 'personal', collections: readonly CalCollection[], me: string): CalCollection | undefined {
  const usable = collections.filter((collection) => collection.computed === '' && !collection.readOnly);
  if (kind === 'family') return usable.find((collection) => collection.family);
  return usable.find((collection) => collection.owner === me && !collection.work) ?? usable.find((collection) => collection.family);
}
