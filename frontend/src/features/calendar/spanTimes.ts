/**
 * @file spanTimes.ts
 * @description The start and end of an event being written, where the end may fall on the next day: a To earlier than From ends the next day (a night shift, an evening flight), moving From keeps the length even past midnight, and a slot dragged to the bottom of a day ends at 00:00 the next day. Two shapes: minutes after midnight of the start day, where the end may be 1440 or more (the drag popover, the phone's sheet, the new-event draft), and `HH:MM` with an end day (the panels' When rows). Pure, so the fields and the tests agree.
 * Used by: TimeSpanFields, WhenRows, NewEventPanel and the calendar page's typed-entry hand-off.
 */
import { addDays, clockOf, daysBetween } from '@/lib/calendarDates';
import type { EventDraft } from '@/stores/calendarStore';

const DAY = 1440;

/** "16:45" to minutes after midnight. */
export const minutesOfClock = (value: string) => Number(value.slice(0, 2)) * 60 + Number(value.slice(3, 5));

/** A span in minutes after midnight of its first day; `to` is past 1440 when it ends on the next day. */
export interface MinuteSpan {
  from: number;
  to: number;
}

/** The end after To was set to `toClock` (minutes on the clock): earlier than the start is the next day. */
export function endAt(from: number, toClock: number): number {
  return toClock < from ? toClock + DAY : toClock;
}

/** The span after From moved: the length stays, and an end past midnight is on the next day. */
export function fromMoved(span: MinuteSpan, nextFrom: number): MinuteSpan {
  return { from: nextFrom, to: nextFrom + Math.max(0, span.to - span.from) };
}

/** Whether the span ends on a later day than it starts (an end at 00:00 the next day does). */
export const endsNextDay = (span: MinuteSpan) => span.to >= DAY;

/** The panels' shape: `HH:MM` times and the day the event ends on. */
export interface ClockSpan {
  day: string;
  endDay: string;
  start: string;
  end: string;
}

/** To set to `to` on an event that starts and ends on one day: earlier than From ends the next day. */
export function clockEndSet(span: ClockSpan, to: string): Pick<ClockSpan, 'start' | 'end' | 'endDay'> {
  return { start: span.start, end: to, endDay: to < span.start ? addDays(span.day, 1) : span.day };
}

/** From set to `start` on an event that starts and ends on one day: the length stays, past midnight too. */
export function clockStartSet(span: ClockSpan, start: string): Pick<ClockSpan, 'start' | 'end' | 'endDay'> {
  const length = Math.max(0, minutesOfClock(span.end) - minutesOfClock(span.start));
  const end = minutesOfClock(start) + length;
  return { start, end: clockOf(end), endDay: addDays(span.day, Math.floor(end / DAY)) };
}

/** The new-event draft's times as the When rows show them. */
export function draftWhen(draft: Pick<EventDraft, 'day' | 'from' | 'to'>, lastDay: string | undefined): ClockSpan {
  if (draft.from === null) return { day: draft.day, endDay: lastDay ?? draft.day, start: '', end: '' };
  const to = draft.to ?? draft.from + 60;
  return { day: draft.day, endDay: addDays(draft.day, Math.floor(to / DAY)), start: clockOf(draft.from), end: clockOf(to) };
}

/** A change of the When rows written into a timed draft: the end is kept as minutes after midnight of the (new) start day. */
export function draftTimesChanged(draft: Pick<EventDraft, 'day' | 'from' | 'to'>, change: Partial<ClockSpan>): Pick<EventDraft, 'day' | 'from' | 'to'> {
  const from = draft.from ?? 0;
  const to = draft.to ?? from + 60;
  const day = change.day ?? draft.day;
  if (change.start !== undefined && change.end !== undefined) {
    // Both times (the one-day rows): the end day says how far the end is.
    const endDay = change.endDay ?? day;
    return { day, from: minutesOfClock(change.start), to: daysBetween(day, endDay) * DAY + minutesOfClock(change.end) };
  }
  if (change.start !== undefined) {
    // The start of an event over midnight moved (day and time): it keeps its length.
    const moved = fromMoved({ from, to }, minutesOfClock(change.start));
    return { day, ...moved };
  }
  if (change.end !== undefined) {
    return { day, from, to: daysBetween(day, change.endDay ?? day) * DAY + minutesOfClock(change.end) };
  }
  return { day, from, to };
}
