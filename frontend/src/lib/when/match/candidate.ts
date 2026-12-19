/**
 * @file candidate.ts
 * @description A candidate is one possible span found by a matcher: a token range, how many connector tokens before it
 * leave the title with it (`lead`), the tie-break priority and the data resolve needs. The `t` field names the role; the
 * overlap pass keeps the longest candidates first and then the lowest priority number.
 * Used by: every matcher, select.ts, derive.ts.
 */
import type { Freq } from '../lexicon';
import type { SpanKind } from '../types';

export interface DateData {
  t: 'date';
  days: number;
  ordinalDay: number | null;
  mismatch: boolean;
  word: 'today' | 'tonight' | null;
  /** Weekday index when the date came from a bare weekday ("tuesday"), which rolls a week if its time has passed. */
  bareWd: number | null;
}
export interface TimeData {
  t: 'time';
  start: number | null;
  end: number | null;
  hint: '' | 'around' | 'by';
  allDay: boolean;
}
export interface DurationData {
  t: 'duration';
  minutes: number;
}
export interface RepeatData {
  t: 'repeat';
  freq: Freq;
  interval: number;
  wds: number[];
  /** 1..4 or -1 for "every last friday". */
  nth: number | null;
}
export interface UntilData {
  t: 'until';
  days: number;
}
export interface TermData {
  t: 'term';
}
export interface ForData {
  t: 'for';
  ids: string[];
  withAuthor: boolean;
}
export interface PlaceData {
  t: 'place';
  ref: string | null;
}
export interface CalendarData {
  t: 'calendar';
  calendar: 'family' | 'personal';
}

export interface ZoneData {
  t: 'zone';
  tzid: string;
}

export type CandidateData = ZoneData | DateData | TimeData | DurationData | RepeatData | UntilData | TermData | ForData | PlaceData | CalendarData;

export interface Candidate {
  kind: SpanKind;
  start: number;
  end: number;
  lead: number;
  prio: number;
  data: CandidateData;
}

/** Tie-break order at equal length: calendar phrase, place, repeat, date, time, person. */
export const PRIO = { calendar: 0, place: 1, repeat: 2, date: 3, time: 4, for: 5, zone: 6 } as const;
