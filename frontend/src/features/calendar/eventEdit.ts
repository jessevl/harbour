/**
 * @file eventEdit.ts
 * @description The pure half of editing an event in the panel: the draft's fields as the panel shows them (title, times, who, place, car, notes), whether the draft differs from where it started, what is wrong with it, and the patch that one Save writes, worked out for the scope the person chose. The draft is in the household's zone (what the blocks show); the patch is in the event's own zone, so an event keeps its TZID. A series-wide time change moves the series' own start by the same days, not the start of the occurrence the panel shows. A draft that names another end day than it started with (a block resized to midnight) says its own distance from the start. Also the scope choices (`EDIT_SCOPES`), the helpers a dragged block shares with the panel, and the read-only panel's when and who in words.
 * Used by: the event draft hook, the event panel and the block-edit hook.
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import type { CalCollection, CalObject, EventTime, Instance, Reminder } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addDays, clock, dayLabel, daysBetween, dayOf, zoneOr } from '@/lib/calendarDates';
import { daysOf, forEveryone } from '@/lib/calendarFilter';
import { spanLabel } from '@/lib/daySpan';

dayjs.extend(utc);
dayjs.extend(timezone);

/** What the panel lets a person change. Times are `HH:MM` on the household's clock; an all-day event has none. */
export interface EditFields {
  title: string;
  day: string;
  endDay: string;
  start: string;
  end: string;
  forIds: string[];
  place: string;
  car: boolean;
  /** Minutes of travel before the start; 0 for none. */
  travel: number;
  /** The event's notes (DESCRIPTION), which mail's "Bring: …" line is added to. */
  notes: string;
  /** The series' RRULE value (empty: it does not repeat). A change goes to the series or to this and following, never to one occurrence. */
  rrule: string;
  /** The series' own reminders (VALARMs), as the server lists them. A change goes to the series or to this and following, like the repeat. */
  reminders: Reminder[];
  /** The zone the event keeps its times in (its TZID); unset where the panel does not offer it. A new zone keeps the clock time and reads it in that zone (withZone). */
  zone?: string;
  /** The video call a person added (RFC 7986 CONFERENCE); unset where the panel does not offer it, empty for none. */
  conference?: string;
  /** Show as: busy (opaque) or free (transparent). Unset where the panel does not offer it. */
  transp?: 'opaque' | 'transparent';
}

/** Where a change goes: one occurrence, it and the ones after it, or the whole series. */
export type EditScope = 'occurrence' | 'following' | 'series';

export interface EditPatch {
  /** The new value of each changed field, as the server takes it. */
  to: Record<string, unknown>;
  /** The value of each of those fields as the draft started. */
  started: Record<string, unknown>;
}

/** The notes an occurrence shows: its own override's, else the series'. Empty when the level hides them. */
export function notesOf(object: Pick<CalObject, 'master' | 'overrides'> | undefined, recurrenceId: string | null): string {
  const own = recurrenceId ? object?.overrides.find((o) => o.recurrenceId === recurrenceId) : undefined;
  return own?.description ?? object?.master.description ?? '';
}

export function fieldsOf(instance: Pick<Instance, 'summary' | 'start' | 'end' | 'allDay' | 'for' | 'location' | 'car'> & { travel?: number }, notes = '', rrule = '', reminders: readonly Reminder[] = []): EditFields {
  return {
    title: instance.summary,
    day: dayOf(instance.start),
    endDay: dayOf(instance.end),
    start: instance.allDay ? '' : clock(instance.start),
    end: instance.allDay ? '' : clock(instance.end),
    forIds: [...instance.for],
    place: instance.location ?? '',
    car: instance.car,
    travel: instance.travel ?? 0,
    notes,
    rrule,
    reminders: [...reminders],
  };
}

/** The draft as a change would write it: text trimmed. */
const normal = (fields: EditFields): EditFields => ({ ...fields, title: fields.title.trim(), place: fields.place.trim(), notes: fields.notes.trim() });

/** True when the draft differs from where it started; whitespace around the title or place is not a change. */
export function isDirty(base: EditFields, draft: EditFields): boolean {
  return JSON.stringify(normal(base)) !== JSON.stringify(normal(draft));
}

/** What stops a draft from being saved, in words; null when it can be. */
export function problemOf(base: EditFields, draft: EditFields): string | null {
  if (draft.title.trim() === '') return 'Give the event a title.';
  // An event that starts and ends on one day has to end after it starts. An all-day event that gets a time ends on its last day, so what counts is where the draft ends; a one-day event whose To went before From ends the next day, which the draft's end day says.
  const oneDay = base.start === '' ? draft.endDay === draft.day : base.endDay === base.day && draft.endDay === draft.day;
  if (draft.start !== '' && oneDay && draft.end <= draft.start) return 'It has to end after it starts.';
  return null;
}

/** Removing the time: the draft becomes all-day. Its end day is the day after the last day, as iCalendar's DATE end has it; an end at midnight already is that day. */
export function withoutTime(draft: EditFields): EditFields {
  const exclusive = draft.end === '00:00' && draft.endDay > draft.day ? draft.endDay : addDays(draft.endDay, 1);
  return { ...draft, start: '', end: '', endDay: exclusive };
}

/** The next half hour after `nowMinutes` (minutes after midnight), held so that an hour from it is still the same day. */
export function nextHalfHour(nowMinutes: number): number {
  return Math.min(Math.ceil((nowMinutes + 1) / 30) * 30, 22 * 60 + 30);
}

/** Adding a time back: the next half hour after `nowMinutes` and an hour from it, held inside the day. It ends on the last day the all-day event covered. */
export function withTime(draft: EditFields, nowMinutes: number): EditFields {
  const from = nextHalfHour(nowMinutes);
  const clockOf = (minutes: number) => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
  const last = draft.endDay > draft.day ? addDays(draft.endDay, -1) : draft.day;
  return { ...draft, start: clockOf(from), end: clockOf(from + 60), endDay: last };
}

/** A reminder's absolute time (the server sends alarms in UTC) as the household's clock says it: "Reminder at 20:00 on Thu 12 Nov". Display only; the alarm itself keeps its zone. */
export function reminderLabel(at: string, tz: string): string {
  const local = dayjs(at).tz(tz).format();
  return `Reminder at ${clock(local)} on ${dayLabel(dayOf(local))}`;
}

/** When an event is, in words, for the panel of someone who may not change it: "Wed 11 Nov · 16:45 to 18:15", "Fri 20 Nov 18:00 to Sun 22 Nov 16:00" for one that ends on another day, "Wed 11 – Fri 13 Nov · all day". */
export function whenWords(instance: Pick<Instance, 'start' | 'end' | 'allDay'>): string {
  if (instance.allDay) {
    const { first, last } = daysOf(instance);
    return `${spanLabel({ day: first, endDay: last })} · all day`;
  }
  const first = dayOf(instance.start);
  const endDay = dayOf(instance.end);
  if (endDay === first) return `${dayLabel(first)} · ${clock(instance.start)} to ${clock(instance.end)}`;
  return `${dayLabel(first)} ${clock(instance.start)} to ${dayLabel(endDay)} ${clock(instance.end)}`;
}

/** Who an event is for, in words, for the panel of someone who may not change it: the people it names, "Everyone" for a household item, else the owner of the calendar it is in (a personal event for nobody is its owner's); empty when none of that is known. */
export function forLine(instance: Instance, people: readonly Person[], collection: CalCollection | undefined): string {
  const names = people.filter((p) => instance.for.includes(p.id)).map((p) => p.name);
  if (names.length > 0) return names.join(', ');
  if (forEveryone(instance, collection)) return 'Everyone';
  return people.find((p) => p.id === collection?.owner)?.name ?? '';
}

/** A wall time on `day` at `hhmm` on the household's clock, written in the event's own zone. */
export function inEventZone(day: string, hhmm: string, tz: string, tzid: string): { dateTime: string; tzid: string } {
  if (tzid === tz) return { dateTime: `${day}T${hhmm}:00`, tzid };
  return { dateTime: dayjs.tz(`${day}T${hhmm}:00`, tz).tz(tzid).format('YYYY-MM-DDTHH:mm:ss'), tzid };
}

const sameTime = (a: EventTime | undefined, b: EventTime | undefined) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);

export interface EditContext {
  tz: string;
  /** The zone the event keeps its times in. */
  tzid: string;
  scope: EditScope;
  /** The series' own first start and end, which a series-wide time change moves. */
  masterStart?: EventTime | undefined;
  masterEnd?: EventTime | undefined;
  /** The end stays where it was in days while the start moves (a top edge dragged to another day), not moved with it. */
  pinEnd?: boolean;
}

/** The date part of `time` (a wall time or a DATE), or `fallback` when there is none. */
const wallDay = (time: EventTime | undefined, fallback: string) => (time ? ('dateTime' in time ? time.dateTime.slice(0, 10) : time.date) : fallback);

/**
 * The patch that saving `draft` writes. One patch carries every changed field; the `started` values are the draft's
 * own starting values, so a change made elsewhere while editing is reported as a conflict by the server.
 */
export function patchOf(base: EditFields, draft: EditFields, ctx: EditContext): EditPatch {
  const a = normal(base);
  const b = normal(draft);
  const to: Record<string, unknown> = {};
  const started: Record<string, unknown> = {};
  const set = (field: string, next: unknown, was: unknown) => {
    to[field] = next;
    started[field] = was;
  };
  if (a.title !== b.title) set('summary', b.title, a.title);
  if (a.place !== b.place) set('location', b.place, a.place === '' ? null : a.place);
  if (a.car !== b.car) set('car', b.car, a.car);
  if (a.travel !== b.travel) set('travel', b.travel, a.travel);
  if ((a.conference ?? '') !== (b.conference ?? '')) set('conference', b.conference ?? '', a.conference ? a.conference : null);
  // The started value is left open: an all-day event without TRANSP reads as free, which the stored text does not say.
  if (b.transp && a.transp !== b.transp) set('transp', b.transp, null);
  if (a.notes !== b.notes) set('description', b.notes, a.notes === '' ? null : a.notes);
  // One occurrence cannot have its own rule: the panel offers the repeat only for the series and for this and following.
  if (a.rrule !== b.rrule && ctx.scope !== 'occurrence') set('rrule', b.rrule, a.rrule === '' ? null : a.rrule);
  if (ctx.scope !== 'occurrence' && JSON.stringify(a.reminders) !== JSON.stringify(b.reminders)) set('reminders', b.reminders, a.reminders);
  if (JSON.stringify(a.forIds) !== JSON.stringify(b.forIds)) set('for', b.forIds, a.forIds);

  const wasAllDay = a.start === '';
  const nowAllDay = b.start === '';
  const series = ctx.scope === 'series';
  if (wasAllDay || nowAllDay) {
    // The first day of the series (or of the event) as it is stored; a series moves by the same days as the occurrence shown.
    const masterDay = series ? wallDay(ctx.masterStart, a.day) : a.day;
    const dayW = (day: string) => addDays(masterDay, daysBetween(a.day, day));
    // A wall time on `day`, written in the event's zone (the household's when the event had only dates).
    const place = (day: string, hhmm: string) => {
      const here = inEventZone(day, hhmm, ctx.tz, ctx.tzid);
      if (!series) return here;
      return { dateTime: `${addDays(masterDay, daysBetween(a.day, day) + daysBetween(day, here.dateTime.slice(0, 10)))}T${here.dateTime.slice(11)}`, tzid: ctx.tzid };
    };
    if (nowAllDay) {
      // A timed event's last day is the day it ends on, unless it ends at midnight, which is the exclusive end already.
      const lasted = wasAllDay || (a.end === '00:00' && a.endDay > a.day) ? daysBetween(a.day, a.endDay) : daysBetween(a.day, a.endDay) + 1;
      const endExclusive = wasAllDay ? b.endDay : addDays(b.day, lasted);
      const startFrom: EventTime = series && ctx.masterStart ? ctx.masterStart : wasAllDay ? { date: a.day } : inEventZone(a.day, a.start, ctx.tz, ctx.tzid);
      const endFrom: EventTime = series && ctx.masterEnd ? ctx.masterEnd : wasAllDay ? { date: a.endDay } : inEventZone(a.endDay, a.end, ctx.tz, ctx.tzid);
      const nextStart: EventTime = { date: dayW(b.day) };
      const nextEnd: EventTime = { date: dayW(endExclusive) };
      if (!sameTime(nextStart, startFrom)) set('start', nextStart, startFrom);
      if (!sameTime(nextEnd, endFrom)) set('end', nextEnd, endFrom);
    } else {
      // A time comes back to an all-day event: wall times on the event's days, in its zone.
      const startFrom: EventTime = series && ctx.masterStart ? ctx.masterStart : { date: a.day };
      const endFrom: EventTime = series && ctx.masterEnd ? ctx.masterEnd : { date: a.endDay };
      set('start', place(b.day, b.start), startFrom);
      set('end', place(b.endDay, b.end), endFrom);
    }
    return { to, started };
  }

  // Another zone for a timed event: the draft's times (the household's clock, moved by withZone) are written in the new zone, which is the wall time the event had.
  if (!wasAllDay && b.zone && b.zone !== (a.zone ?? ctx.tzid)) {
    const from = a.zone ?? ctx.tzid;
    set('start', inEventZone(b.day, b.start, ctx.tz, b.zone), inEventZone(a.day, a.start, ctx.tz, from));
    set('end', inEventZone(b.endDay, b.end, ctx.tz, b.zone), inEventZone(a.endDay, a.end, ctx.tz, from));
    return { to, started };
  }

  if (!wasAllDay) {
    const moved = b.day !== a.day;
    const shift = daysBetween(a.day, b.day);
    const startChanged = moved || a.start !== b.start;
    // A block resized to the same clock time on another day changes its end too.
    const endChanged = moved || a.end !== b.end || a.endDay !== b.endDay;
    // The occurrence's own wall times, or the series' own when the whole series moves (by the same days).
    const at = (day: string, hhmm: string, master: EventTime | undefined, masterFallbackDay: string, extraDays = 0) => {
      const here = inEventZone(day, hhmm, ctx.tz, ctx.tzid);
      if (!series) return here;
      const offset = daysBetween(day, here.dateTime.slice(0, 10));
      return { dateTime: `${addDays(wallDay(master, masterFallbackDay), shift + extraDays + offset)}T${here.dateTime.slice(11)}`, tzid: ctx.tzid };
    };
    const startFrom = series && ctx.masterStart ? ctx.masterStart : inEventZone(a.day, a.start, ctx.tz, ctx.tzid);
    const endFrom = series && ctx.masterEnd ? ctx.masterEnd : inEventZone(a.endDay, a.end, ctx.tz, ctx.tzid);
    if (startChanged) {
      const next = at(b.day, b.start, ctx.masterStart, a.day);
      if (!sameTime(next, startFrom)) set('start', next, startFrom);
    }
    if (endChanged) {
      // The end keeps its distance in days from the start; the series' own end falls back to the same distance from its start.
      // A draft that names another end day (a block resized to midnight, or moved across it) says its own distance.
      const gap = daysBetween(a.day, a.endDay);
      const gapNow = b.endDay === a.endDay && !ctx.pinEnd ? gap : daysBetween(b.day, b.endDay);
      const next = at(addDays(b.day, gapNow), b.end, ctx.masterEnd, addDays(wallDay(ctx.masterStart, a.day), gap), gapNow - gap);
      if (!sameTime(next, endFrom)) set('end', next, endFrom);
    }
  }
  return { to, started };
}

/** An occurrence of a repeating event: a change to it has to say where it goes. */
export function isRepeating(instance: Pick<Instance, 'recurrenceId'>, object: Pick<CalObject, 'master'> | undefined): boolean {
  return Boolean(object?.master.rrule) && instance.recurrenceId !== null;
}

/** The context of a patch for an event: its own zone (or the household's when it has none) and the series' own times. */
export function editContext(object: Pick<CalObject, 'master'> | undefined, tz: string, scope: EditScope): EditContext {
  const master = object?.master;
  const tzid = master?.start && 'dateTime' in master.start ? zoneOr(master.start.tzid, tz) : tz;
  return { tz, tzid, scope, masterStart: master?.start, masterEnd: master?.end };
}

/** The three places a change to a repeating event can go, with the words the panel and the block's popover use. */
export const EDIT_SCOPES: ReadonlyArray<{ value: EditScope; label: string; delete: string }> = [
  { value: 'occurrence', label: 'Only this event', delete: 'Delete this event' },
  { value: 'following', label: 'This and following', delete: 'Delete this and following' },
  { value: 'series', label: 'All events', delete: 'Delete all events' },
];

/** A zone's own name for people: "America/New_York" is "New York". */
export function zoneName(tzid: string): string {
  return (tzid.split('/').at(-1) ?? tzid).replace(/_/g, ' ');
}

/** What the event's zone row says: the time in its own zone beside the time here ("15:00 New York · 21:00 here"); null when the zone is the household's. */
export function zoneWords(day: string, hhmm: string, tz: string, tzid: string): string | null {
  if (tzid === tz) return null;
  const there = inEventZone(day, hhmm, tz, tzid);
  return `${there.dateTime.slice(11, 16)} ${zoneName(tzid)} · ${hhmm} here`;
}

/** The draft's change when a timed event gets another time zone: its wall-clock times stay as they are and are read in the new zone ("15:00 here" is 15:00 in New York now, which is 21:00 here), as Google Calendar does. The draft is on the household's clock, so its day and times move to where the same wall time falls here; the patch then writes them back in the new zone. */
export function withZone(fields: Pick<EditFields, 'day' | 'start' | 'endDay' | 'end' | 'zone'>, zone: string, tz: string): Pick<EditFields, 'day' | 'start' | 'endDay' | 'end' | 'zone'> {
  const from = fields.zone ?? tz;
  const here = (day: string, hhmm: string) => {
    const wall = inEventZone(day, hhmm, tz, from).dateTime;
    return dayjs.tz(wall, zone).tz(tz).format('YYYY-MM-DDTHH:mm');
  };
  const start = here(fields.day, fields.start);
  const end = here(fields.endDay, fields.end);
  return { zone, day: start.slice(0, 10), start: start.slice(11), endDay: end.slice(0, 10), end: end.slice(11) };
}

/** The event's time range in its own zone beside the range here ("09:00–10:00 New York · 15:00–16:00 here"); null when the zone is the household's. */
export function zoneRangeWords(day: string, start: string, endDay: string, end: string, tz: string, tzid: string): string | null {
  if (tzid === tz) return null;
  const clockThere = (d: string, hhmm: string) => inEventZone(d, hhmm, tz, tzid).dateTime.slice(11, 16);
  return `${clockThere(day, start)}–${clockThere(endDay, end)} ${zoneName(tzid)} · ${start}–${end} here`;
}

/** What a new event's zone row says: the time as typed, in the event's own zone, beside the household's clock ("09:00 New York · 15:00 here"); null when the zone is the household's. */
export function newZoneWords(day: string, hhmm: string, tz: string, tzid: string): string | null {
  if (tzid === tz) return null;
  return `${hhmm} ${zoneName(tzid)} · ${dayjs.tz(`${day}T${hhmm}:00`, tzid).tz(tz).format('HH:mm')} here`;
}

/** The hour labels of a second gutter: the clock in `zone` for each whole hour of `day` on the household's clock, "09:00" and "15:00" for Amsterdam and New York, or "+1" where the other zone's day is the next one. */
export function gutterHours(day: string, tz: string, zone: string): string[] {
  return Array.from({ length: 24 }, (_, h) => {
    const there = dayjs.tz(`${day}T${String(h).padStart(2, '0')}:00:00`, tz).tz(zone);
    const label = there.format('HH:mm');
    const offset = there.format('YYYY-MM-DD');
    return offset > day ? `${label} +1` : offset < day ? `${label} −1` : label;
  });
}

/** A zone's short name for a gutter heading at `day` ("EST", "CET"), else its city. */
export function zoneShort(day: string, zone: string): string {
  const part = new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'short' }).formatToParts(new Date(`${day}T12:00:00Z`)).find((p) => p.type === 'timeZoneName')?.value;
  return part && !part.startsWith('GMT') ? part : zoneName(zone);
}
