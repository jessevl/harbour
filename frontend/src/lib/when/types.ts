/**
 * @file types.ts
 * @description Public types of the typed-entry parser; they mirror shared/when-vectors.schema.json (context and expect).
 * Offsets in Span are UTF-16 code units, end exclusive, so they index the input string directly.
 * Used by: index.ts, every matcher, and the chip entry in the calendar feature.
 */

export type SpanKind = 'for' | 'date' | 'time' | 'repeat' | 'place' | 'calendar' | 'guest' | 'zone';

export interface Span {
  kind: SpanKind;
  start: number;
  end: number;
  text: string;
}

export interface WhenPerson {
  id: string;
  name: string;
  role: 'adult' | 'kid' | 'contact';
  group: string | null;
}

export interface WhenPlace {
  ref: string;
  name: string;
  aliases: string[];
}

/** A person of the contacts the line can name after "with": the address they are invited at. */
export interface WhenContact {
  name: string;
  email: string;
}

export interface WhenGuest {
  email: string;
  /** The contact's name; empty for an address typed in full. */
  name: string;
}

export interface WhenContext {
  /** IANA zone the wall-clock times are local to. */
  tz: string;
  /** ISO 8601 instant with offset. */
  now: string;
  author: string;
  people: WhenPerson[];
  places: WhenPlace[];
  /** Contacts that "with <name>" can match; none when omitted. */
  contacts?: WhenContact[];
  /** The first day (YYYY-MM-DD) of the week on screen. When that week does not hold today, a bare weekday is read inside it; in the current week it stays the next occurrence. */
  viewStart?: string;
}

export interface WhenRepeat {
  /** RFC 5545 RRULE value without UNTIL or COUNT. */
  rrule: string;
  until: string | null;
  termOnly: boolean;
}

export interface PlaceRef {
  ref: string | null;
  text: string;
}

export type WhenWarning = 'weekday-mismatch' | 'past-time';

export interface WhenParse {
  title: string;
  for: string[];
  /** People invited: addresses typed in the line and contacts named after "with". */
  guests: WhenGuest[];
  start: string | null;
  end: string | null;
  allDay: boolean;
  tzid: string;
  repeat: WhenRepeat | null;
  place: PlaceRef | null;
  calendar: 'family' | 'personal';
  timeHint: 'around' | 'by' | null;
  spans: Span[];
  warnings: WhenWarning[];
}
