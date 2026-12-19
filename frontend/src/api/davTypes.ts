/**
 * @file davTypes.ts
 * @description The shapes of docs/api/calendars.md: collections, events and their objects, the instances of a window, dinners, birthdays, the status counts and the write bodies. Hand-written from the contract; the names of custom properties are the generated `key`s.
 * Used by: the calendar API, the sync engine, the calendar store and the calendar views (and, for `Level` and the collection shape, the contacts and settings screens).
 */
import type { Hue } from './types';

/** The levels a viewer can have, lowest first (docs/api/calendars.md, Visibility). */
export type Level = 'hidden' | 'busy' | 'busy-place' | 'titles' | 'everything';

export interface CalCollection {
  id: string;
  kind: string;
  slug: string;
  name: string;
  hue: Hue;
  description: string;
  /** The owning user; empty for the family space. */
  owner: string;
  family: boolean;
  source: string;
  /** `meals`, `birthdays`, `care`, `holidays`, `connector`, or empty. */
  computed: string;
  component: string;
  work: boolean;
  leaveOut: boolean;
  readOnly: boolean;
  level: Level;
  order: number;
  davPath: string;
  modseq: number;
  ruleEpoch: number;
  /** The origin line of the calendar's events for the viewer: "Your calendar", "Family calendar", "Outlook (work) · read-only". */
  origin?: string;
  /** The default reminder of the calendar for events with a time and for all-day events: a duration such as `-PT15M`, empty for none. New web events get it. */
  alarmTimed?: string;
  alarmDay?: string;
}

/** A start or an end: a date (all-day), or a date-time with its zone, in UTC (`Z`) or floating. */
export type EventTime = { date: string } | { dateTime: string; tzid?: string };

export interface Reminder {
  id: string;
  /** `-PT15M` or an absolute time. */
  trigger: string;
  related: 'start' | 'end';
}

export type EventStatus = 'confirmed' | 'tentative' | 'cancelled';

/** The modelled fields of an event. Every one is optional because a lower level keeps fewer of them. */
export interface EventFields {
  uid?: string;
  summary?: string;
  description?: string;
  location?: string;
  place?: string;
  start?: EventTime;
  end?: EventTime;
  allDay?: boolean;
  rrule?: string;
  exdates?: EventTime[];
  rdates?: EventTime[];
  for?: string[];
  termOnly?: boolean;
  /** The event needs the household’s car. */
  car?: boolean;
  /** Minutes of travel before the start (X-HARBOUR-TRAVEL); absent for none. */
  travel?: number;
  /** The Message-ID of the mail the event was made from, written on create only (calendars.md, `source`). */
  source?: string;
  reminders?: Reminder[];
  status?: EventStatus;
  transp?: 'opaque' | 'transparent';
  class?: 'public' | 'private' | 'confidential';
  url?: string;
  /** The video call a person added (RFC 7986 CONFERENCE;FEATURE=VIDEO). */
  conference?: string;
  /** The people invited; a cancellation is sent to them when the event is deleted. */
  attendees?: Array<{ email: string; name?: string; partstat?: string; role?: string }>;
  /** Who sent the invitations (set once guests were invited); a change is only offered to the guests for an event that has one. */
  organizer?: { email: string; name?: string };
}

/** Where an event came from: the mail it was made from. `label` is the whole origin line ("From a mail from De Berkhof"); `thread` is empty when the viewer does not read that mail. */
export interface EventSource {
  messageId: string;
  thread: string;
  label: string;
}

export interface CalObject {
  id: string;
  collection: string;
  href: string;
  uid: string;
  etag: string;
  level: Level;
  readOnly: boolean;
  updated: string;
  master: EventFields;
  overrides: Array<EventFields & { recurrenceId: string }>;
  /** The join address the provider gave the event (Google's Meet, Microsoft's Teams meeting), for a viewer who sees it in full. */
  conference?: string;
  /** Set on this device while the object's queued writes have not reached the server. */
  pending?: boolean;
}

export interface Instance {
  key: string;
  object: string;
  collection: string;
  recurrenceId: string | null;
  override: boolean;
  /** RFC 3339 with the display zone's offset; for an all-day instance, midnight of its first day. */
  start: string;
  end: string;
  allDay: boolean;
  summary: string;
  location?: string;
  place?: string;
  for: string[];
  /** Needs the household’s car. */
  car: boolean;
  /** Minutes of travel before the start; absent for none. */
  travel?: number;
  lanes: string[];
  status: EventStatus;
  transp: 'opaque' | 'transparent';
  level: Level;
  hue: Hue | 'gray';
  readOnly: boolean;
  reminders: string[];
  source: EventSource | null;
  /** The event still needs a person: a drop-off or pick-up nobody does yet. Left out when false. */
  open?: boolean;
  /** The care plan that wrote the event, for these children ("From Nina's care plan"). */
  plan?: { children: string[]; /** The occurrence's leg keys that day (an ask to a helper names them). */ legs?: string[] } | null;
  /** A drop-off or pick-up (X-HARBOUR-HANDOFF), so the status line can count the open ones. */
  handoff?: 'drop' | 'pick';
  /** The join address of the event's video call (Teams, Meet, Zoom, Whereby, Jitsi), for a viewer who sees it in full. */
  video?: string;
  /** How many people are invited besides the organiser; absent for none. */
  guests?: number;
  /** Set on this device while a time change waits for the server's answer. */
  pending?: boolean;
}

export interface Meal {
  id: string;
  /** `YYYY-MM-DD`. */
  date: string;
  dish: string;
  cook: string;
  verb: 'cooks' | 'picks';
  anyone: boolean;
  noCooking: boolean;
  reason: string;
}

export interface Birthday {
  card: string;
  book: string;
  name: string;
  shortName: string;
  date: string;
  turns: number | null;
  user: string;
}

/** A public holiday of the household's country in a window (calendars.md, Public holidays). */
export interface Holiday {
  /** `YYYY-MM-DD`. */
  date: string;
  /** In the country's own words: "Koningsdag". */
  name: string;
  /** What to know about the day ("Not a day off for everyone."), else empty. */
  note: string;
  country: string;
}

export interface WindowStatus {
  events: number;
  dinners: { days: number; planned: number };
}

export interface RangeCollection {
  id: string;
  modseq: number;
  ruleEpoch: number;
  level: Level;
}

/** The answer of `GET /api/calendar/range`. */
export interface RangeAnswer {
  tz: string;
  from: string;
  to: string;
  version: string;
  collections: RangeCollection[];
  objects: CalObject[];
  instances: Instance[];
  meals: Meal[];
  birthdays: Birthday[];
  /** Absent in answers the device cached before the server sent them. */
  holidays?: Holiday[];
  status: WindowStatus;
}

/** A change of one field: the value the person started from and the new one. */
export interface FieldChange {
  from: unknown;
  to: unknown;
}

export type EventScope = 'series' | 'occurrence' | 'following';

export interface PatchBody {
  scope?: EventScope;
  recurrenceId?: string;
  collection?: string;
  changes: Record<string, FieldChange>;
}

/** What a typed line sends: the text, the moment it was parsed and the fields a chip changed. */
export interface EntryBody {
  text: string;
  now: string;
  /** The first day of the week on screen, so "wed 14:00" means that week's Wednesday when it is not this week. */
  view?: string;
  edits?: EventFields;
}

export type CreateBody = { collection: string; event: EventFields } | { entry: EntryBody; collection?: string };

export interface WriteResult {
  object: CalObject;
  conflicts: string[];
}

export interface CreateResult {
  object: CalObject;
  instances: Instance[];
}

/** A card as `docs/api/contacts.md` shows it. Fields beyond the ones the device indexes are kept as sent. */
export interface Card {
  id: string;
  book: string;
  folder: string;
  href: string;
  uid: string;
  etag: string;
  version: string;
  homes: string[];
  updated: string;
  kind: 'individual' | 'group' | 'org';
  name: { full: string; given?: string; family?: string; prefix?: string; suffix?: string };
  nickname?: string;
  org?: string;
  title?: string;
  phones?: Array<{ value: string; types?: string[]; pref?: boolean }>;
  emails?: Array<{ value: string; types?: string[]; pref?: boolean }>;
  addresses?: Array<Record<string, unknown>>;
  birthday?: string;
  notes?: string;
  urls?: string[];
  photo?: string | null;
  user?: string;
  knowsVia?: Array<{ person: string; how: string }>;
  members?: Array<{ card: string; id: string | null; role: string }>;
}

/** The answer of `GET /api/contacts/changes`. */
export interface BookChanges {
  book: string;
  modseq: number;
  ruleEpoch: number;
  reset: boolean;
  upserts: Card[];
  removed: string[];
}
