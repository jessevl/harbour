/**
 * @file daySpan.ts
 * @description The days an all-day quick add covers: from the first to the last day, both included, and how the ghost and the popover say them ("Wed 11 Nov", "Wed 11 – Fri 13 Nov", "Fri 30 Oct – Mon 2 Nov"). Pure, so the row, the popover and the tests agree.
 * Used by: ui/AllDayRow and features/calendar/DragPopover.
 */
import { dayLabel, dayOfMonth, weekdayShort } from './calendarDates';

export interface DaySpan {
  /** The first day (YYYY-MM-DD). */
  day: string;
  /** The last day, included; never before `day`. */
  endDay: string;
}

/** The span between two days in either order. */
export function spanBetween(a: string, b: string): DaySpan {
  return a <= b ? { day: a, endDay: b } : { day: b, endDay: a };
}

export function spanLabel(span: DaySpan): string {
  if (span.day === span.endDay) return dayLabel(span.day);
  const sameMonth = span.day.slice(0, 7) === span.endDay.slice(0, 7);
  const first = sameMonth ? `${weekdayShort(span.day)} ${dayOfMonth(span.day)}` : dayLabel(span.day);
  return `${first} – ${dayLabel(span.endDay)}`;
}
