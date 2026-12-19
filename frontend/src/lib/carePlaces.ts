/**
 * @file carePlaces.ts
 * @description The words of the plan's place cards and helper card, as pure functions: opening hours in a line ("Mon, Tue, Thu, Fri 08:30–15:00 · Wed till 12:30 · Fri group 3 till 12:15"), where the closed days come from, the next closed stretch, the helpers' usual days ("Tue at ours, 12:00 to 18:00"), the away stretch, and the school year the plan runs in.
 * Used by: the plan page, its place cards and the helper card.
 */
import type { AwayStretch, CarePlace, ClosedDays, HelperDay, PlaceHours } from '@/api/careTypes';
import { dayLabel } from '@/lib/calendarDates';

const NAMES = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

/** "Mon to Fri" for three or more days in a row, else the days with commas; a day named twice counts once. */
export function weekdayWords(weekdays: readonly number[]): string {
  const days = [...new Set(weekdays)].sort((a, b) => a - b);
  const first = days[0];
  const last = days[days.length - 1];
  if (first !== undefined && last !== undefined && days.length >= 3 && last - first === days.length - 1) return `${NAMES[first - 1]} to ${NAMES[last - 1]}`;
  return days.map((d) => NAMES[d - 1] ?? '').join(', ');
}

/** The name of one weekday (1 is Monday). */
export function weekdayName(weekday: number): string {
  return NAMES[weekday - 1] ?? '';
}

/** A place's hours in one line: the first row in full, the others as what differs ("Wed till 12:30"). */
export function hoursWords(hours: readonly PlaceHours[]): string {
  const [first, ...rest] = hours;
  if (!first) return 'No hours entered';
  const head = `${weekdayWords(first.weekdays)} ${first.from}–${first.to}`;
  const more = rest.map((h) => `${weekdayWords(h.weekdays)} ${h.group ? `${h.group} ` : ''}${h.from === first.from ? `till ${h.to}` : `${h.from}–${h.to}`}`);
  return [head, ...more].join(' · ');
}

/** "24 Dec to 1 Jan", or just the day for one day ("20 Nov"). */
export function closedRange(range: Pick<ClosedDays, 'from' | 'to'>): string {
  const short = (d: string) => dayLabel(d).split(' ').slice(1).join(' ');
  return range.from === range.to ? short(range.from) : `${short(range.from)} to ${short(range.to)}`;
}

/** The place's own closed days in words: "24 Dec to 1 Jan · Easter Monday" (a single day shows its label). */
export function closedDaysWords(days: readonly ClosedDays[]): string {
  return days.map((d) => (d.from === d.to && d.label ? d.label : closedRange(d))).join(' · ');
}

/** Where a place's closed days come from, in words. */
export function closedSourceWords(place: Pick<CarePlace, 'closed'>, others: ReadonlyMap<string, string>): string {
  const parts: string[] = [];
  if (place.closed.termCalendar) parts.push('Holidays and study days from the term calendar');
  if (place.closed.like) parts.push(`School holidays, as ${others.get(place.closed.like) ?? 'another place'}`);
  if (place.closed.calendar) parts.push('From the place’s calendar feed');
  if (place.closed.days.length > 0) parts.push(closedDaysWords(place.closed.days));
  return parts.length > 0 ? parts.join(' · ') : 'No closed days entered';
}

/** The next closed stretch as a tag: "Closed 19 Dec to 3 Jan · Christmas break". */
export function nextClosedWords(next: ClosedDays | null): string {
  if (!next) return '';
  return `Closed ${closedRange(next)}${next.label ? ` · ${next.label}` : ''}`;
}

/** A helpers' usual day: "Tue at ours, 12:00 to 18:00" or "Wed at theirs, from 12:30". */
export function helperDayWords(day: Pick<HelperDay, 'weekday' | 'kind' | 'from' | 'to'>): string {
  return day.kind === 'helper-ours' ? `${weekdayName(day.weekday)} at ours, ${day.from} to ${day.to}` : `${weekdayName(day.weekday)} at theirs, from ${day.from}`;
}

/** "Away 23 Nov to 6 Dec". */
export function awayWords(away: AwayStretch): string {
  return `Away ${closedRange(away)}`;
}

/** The school year a date falls in ("2026–27"): from August to July. */
export function schoolYear(date: string): string {
  const year = Number(date.slice(0, 4));
  const start = Number(date.slice(5, 7)) >= 8 ? year : year - 1;
  return `${start}–${String(start + 1).slice(2)}`;
}
