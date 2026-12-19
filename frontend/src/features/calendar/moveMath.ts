/**
 * @file moveMath.ts
 * @description The arithmetic of moving and resizing a block in the day and week grid, as pure functions: snapping to 15 minutes, where a block lands when it is dropped (the point that was grabbed stays under the pointer), the new end of a resize (by the distance the pointer moved, never shorter than 15 minutes, never past midnight), the draft fields a move or a resize turns into (the same fields the panel edits, so eventEdit writes the patch), which blocks may be dragged at all, and a block shown at its proposed place before the change is written.
 *
 * Used by: the block-edit hook, the time grid and the resize handle.
 */
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import { addDays, dayOf, daysBetween, minutesOf } from '@/lib/calendarDates';
import type { EditFields } from './eventEdit';
import { hhmm, hourPx, SNAP_MINUTES } from './layout';

const DAY = 1440;
/** Pixels per minute of the grid as it is drawn now. */
export const pxPerMinute = (): number => hourPx() / 60;

export function snapMinutes(minutes: number): number {
  return Math.round(minutes / SNAP_MINUTES) * SNAP_MINUTES;
}

/** A timed block's place: the day it starts on and minutes after that midnight; `to` is past 24:00 (1440) for a block that runs into the next days. */
export interface DaySpan {
  day: string;
  from: number;
  to: number;
}

/** The place of a timed instance (its length is its own, in the household's wall clock), or null for an all-day instance. */
export function daySpan(instance: Pick<Instance, 'start' | 'end' | 'allDay'>): DaySpan | null {
  if (instance.allDay) return null;
  const day = dayOf(instance.start);
  const from = minutesOf(instance.start);
  return { day, from, to: Math.max(daysBetween(day, dayOf(instance.end)) * DAY + minutesOf(instance.end), from) };
}

/** The part of `span` that falls on `day` (a block over midnight has one per day), or null when none does. */
export function partOn(span: DaySpan, day: string): { from: number; to: number } | null {
  const k = daysBetween(span.day, day);
  if (k < 0) return null;
  const from = k === 0 ? span.from : 0;
  const to = Math.min(span.to - k * DAY, DAY);
  return to > from ? { from, to } : null;
}

/** The day and minute `minutes` after midnight of `day` is (negative: the days before). */
export function normalize(day: string, minutes: number): { day: string; minutes: number } {
  const shift = Math.floor(minutes / DAY);
  return { day: addDays(day, shift), minutes: minutes - shift * DAY };
}

/** `from` held inside the day a block of `duration` minutes sits in: not before midnight, and not so late that it runs past the end of the day. */
export function clampStart(from: number, duration: number): number {
  return Math.min(latestStart(duration), Math.max(0, from));
}

/** The latest start that keeps a block of `duration` minutes inside its day, on the 15-minute grid. */
function latestStart(duration: number): number {
  return Math.max(0, Math.floor((DAY - duration) / SNAP_MINUTES) * SNAP_MINUTES);
}

/**
 * The start a block gets when dropped with the pointer `pointerPx` below the top of the day's column. `grabPx` is how far
 * below the block's top it was picked up, so a block grabbed by its middle lands with its middle under the pointer.
 */
export function dropStart(pointerPx: number, grabPx: number, duration: number): number {
  return clampStart(snapMinutes((pointerPx - grabPx) / pxPerMinute()), duration);
}

/** The start minute (before or after this column's day: it may be negative or past 24:00) a block that is over midnight gets when carried, with no limit to the day. */
export function freeStart(pointerPx: number, grabPx: number): number {
  return snapMinutes((pointerPx - grabPx) / pxPerMinute());
}

/** The end of the last day a block's end is on, which a bottom edge dragged in one column does not leave. */
const lastDayEnd = (end: number) => Math.max(DAY, Math.ceil(end / DAY) * DAY);

/**
 * The end a bottom-edge drag gives: the end it started from plus the distance the pointer has moved, snapped. Going by the
 * distance moved (not by the pointer's position) keeps a short block, which is drawn taller than its length, from jumping
 * when it is picked up.
 */
export function resizedEnd(from: number, end: number, deltaPx: number, days = 0): number {
  return Math.min(lastDayEnd(end) + days * DAY, Math.max(from + SNAP_MINUTES, snapMinutes(end + deltaPx / pxPerMinute() + days * DAY)));
}

/** The start a top-edge drag gives: the start plus the distance moved (and `days` columns to the side), snapped, at least 15 minutes before the end and not above the top of the day it was on. */
export function resizedStart(from: number, end: number, deltaPx: number, days = 0): number {
  return Math.max(days * DAY, Math.min(end - SNAP_MINUTES, snapMinutes(from + deltaPx / pxPerMinute() + days * DAY)));
}

/** The end after `steps` presses of an arrow key (one step is 15 minutes); a block ends within its last day. */
export function steppedEnd(from: number, end: number, steps: number): number {
  return Math.min(lastDayEnd(end), Math.max(from + SNAP_MINUTES, end + steps * SNAP_MINUTES));
}

/** `base` with the block starting at `start` on `day` and keeping its length. */
export function movedFields(base: EditFields, span: DaySpan, day: string, start: number): EditFields {
  const from = normalize(day, start);
  const to = normalize(from.day, from.minutes + (span.to - span.from));
  return { ...base, day: from.day, endDay: to.day, start: hhmm(from.minutes), end: hhmm(to.minutes) };
}

/** `base` with the block ending at `end` minutes after the midnight of its first day (24:00 is midnight of the next day). */
export function resizedFields(base: EditFields, end: number): EditFields {
  const to = normalize(base.day, end);
  return { ...base, endDay: to.day, end: hhmm(to.minutes) };
}

/** `base` with the block starting at `start` minutes after the midnight of its first day (negative: the day before) and ending where it did. */
export function resizedStartFields(base: EditFields, start: number): EditFields {
  const from = normalize(base.day, start);
  return { ...base, day: from.day, start: hhmm(from.minutes) };
}

/** `base` moved by whole days, with its times and length kept: a chip dragged to another day of the month, an all-day event moved in the all-day row. */
export function shiftedFields(base: EditFields, days: number): EditFields {
  return { ...base, day: addDays(base.day, days), endDay: addDays(base.endDay, days) };
}

/** An all-day event ending `days` days later (its end day is the day after its last day, so it keeps at least one day). */
export function lengthenedFields(base: EditFields, days: number): EditFields {
  const endDay = addDays(base.endDay, days);
  return { ...base, endDay: endDay > base.day ? endDay : addDays(base.day, 1) };
}

/** Whether a block may be dragged and resized: an event, timed or all-day, that this person may write, on a calendar that is not computed, and that the server already knows. */
export function isBlockEditable(instance: Instance, object: CalObject | undefined, collection: CalCollection | undefined): boolean {
  if (!object || !collection) return false;
  if (instance.readOnly || object.readOnly || instance.level !== 'everything') return false;
  if (collection.readOnly || collection.computed !== '') return false;
  // A create still waiting has a temporary id; the server cannot take a change to it yet.
  if (instance.object.startsWith('tmp-')) return false;
  return true;
}

/** Where a block is shown instead of where it is: the length while it is resized, the proposal while the choice of scope waits. */
export interface Preview extends DaySpan {
  key: string;
}

/** The instances with the previewed one placed at its proposal (the offset of its own start is kept: this is only drawn). */
export function withPreview(instances: readonly Instance[], preview: Preview | null): readonly Instance[] {
  if (!preview) return instances;
  const at = (day: string, minutes: number, offset: string) => {
    const wall = normalize(day, minutes);
    return `${wall.day}T${hhmm(wall.minutes)}:00${offset}`;
  };
  return instances.map((instance) =>
    instance.key === preview.key ? { ...instance, start: at(preview.day, preview.from, instance.start.slice(19)), end: at(preview.day, preview.to, instance.end.slice(19)) } : instance,
  );
}
