/**
 * @file phoneLine.ts
 * @description What the phone's new-event sheet has understood of the typed line so far. The words that were understood ("Tim", "Tue", "15:30", a place, a guest, a repeat, a zone) leave the title and are kept here as chips, so the title field shrinks to the title ("Dentist") as you type; the sheet's fields read them from here, and a hand change still wins. Pure, so the folding is tested without the sheet.
 * Used by: the phone's new-event sheet.
 */
import type { EventFields } from '@/api/davTypes';
import type { WhenGuest, WhenParse } from '@/lib/when';
import { eventFromParse } from './entry';
import type { MinuteSpan } from './spanTimes';

export interface Heard {
  /** A day or a time was understood. */
  when: boolean;
  day?: string;
  allDay?: boolean;
  range?: MinuteSpan;
  /** True when the range had an end of its own ("15:30 to 16:30"), not only a start. */
  hasEnd?: boolean;
  forIds?: string[];
  zone?: string;
  calendar?: 'family' | 'personal';
  place?: string;
  words: Pick<EventFields, 'location' | 'place' | 'rrule'>;
  guests: WhenGuest[];
}

export const NOTHING: Heard = { when: false, words: {}, guests: [] };

const minutesOfWall = (wall: string) => Number(wall.slice(11, 13)) * 60 + Number(wall.slice(14, 16));

/** What the line says now, on top of what was already heard: a new reading of a part replaces the old one, a part not in the line stays. */
export function absorb(heard: Heard, parse: WhenParse, tz: string): Heard {
  const words = eventFromParse(parse);
  const next: Heard = { ...heard, words: { ...heard.words }, guests: [...heard.guests] };
  if (parse.start) {
    next.when = true;
    const timed = parse.start.length > 10;
    // The words of the day and of the time leave the title one at a time ("Tue", then "15:30"): a line with only a time reads as today, which must not replace the day already heard.
    if (parse.spans.some((span) => span.kind === 'date') || heard.day === undefined) next.day = parse.start.slice(0, 10);
    if (timed) {
      next.allDay = false;
      next.range = { from: minutesOfWall(parse.start), to: parse.end && parse.end.length > 10 ? minutesOfWall(parse.end) : minutesOfWall(parse.start) + 60 };
      next.hasEnd = parse.end !== null;
    } else if (heard.range === undefined) {
      next.allDay = parse.allDay;
    }
  }
  if (parse.for.length > 0) next.forIds = [...new Set([...(heard.forIds ?? []), ...parse.for])];
  if (parse.tzid !== tz) next.zone = parse.tzid;
  if (parse.spans.some((span) => span.kind === 'calendar')) next.calendar = parse.calendar;
  if (parse.place) next.place = parse.place.text;
  if (words.location) next.words.location = words.location;
  if (words.place) next.words.place = words.place;
  if (words.rrule) next.words.rrule = words.rrule;
  for (const guest of parse.guests) if (!next.guests.some((g) => g.email === guest.email)) next.guests.push(guest);
  return next;
}

/** Whether the line says anything that can leave the title. */
export const understoodAnything = (parse: WhenParse): boolean => parse.start !== null || parse.for.length > 0 || parse.place !== null || parse.guests.length > 0 || parse.repeat !== null || parse.spans.some((span) => span.kind === 'calendar' || span.kind === 'zone');
