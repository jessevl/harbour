/**
 * @file calendarDates.ts
 * @description Date arithmetic for the calendar on plain `YYYY-MM-DD` strings (weeks start on the household's first day, Monday or Sunday, which the callers pass; Monday when they do not): the week of a day, the days of a window, the month grid, the title of a range ("9 to 15 November", and with its year for the calendar's own title), a wall time from minutes that may run past midnight, the ISO week number, and "today". Instances carry their times as RFC 3339 strings in the display zone, so the day of an instance is its first ten characters and its time of day characters 11 to 16; nothing here converts zones. In fixtures mode "today" is the moment of the seed's board.
 * Used by: the calendar store, the calendar views, the pane's mini month and the status line.
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import { fixtureMode } from '@/api/fixtures/mode';
import { H3_NOW } from '@/api/fixtures/h3Now';
import type { FirstDay } from './firstDay';

dayjs.extend(utc);
dayjs.extend(timezone);

const FORMAT = 'YYYY-MM-DD';
const day = (date: string) => dayjs.utc(date);

export function addDays(date: string, n: number): string {
  return day(date).add(n, 'day').format(FORMAT);
}

/** The first day (Monday, or Sunday with `first` 0) of the week that holds `date`. */
export function weekStart(date: string, first: FirstDay = 1): string {
  const d = day(date);
  return d.subtract((d.day() - first + 7) % 7, 'day').format(FORMAT);
}

export function daysBetween(from: string, to: string): number {
  return day(to).diff(day(from), 'day');
}

/** `count` days from `from`. */
export function daysFrom(from: string, count: number): string[] {
  return Array.from({ length: count }, (_, i) => addDays(from, i));
}

/** The first day of the month of `date`. */
export function monthStart(date: string): string {
  return day(date).startOf('month').format(FORMAT);
}

export function addMonths(date: string, n: number): string {
  return day(date).add(n, 'month').startOf('month').format(FORMAT);
}

/** The weeks that show a month, from the first day of the week, as 7-day rows. Six rows when needed so the grid keeps its height. */
export function monthGrid(date: string, firstDay: FirstDay = 1): string[][] {
  const first = weekStart(monthStart(date), firstDay);
  const weeks = 6;
  return Array.from({ length: weeks }, (_, w) => daysFrom(addDays(first, w * 7), 7));
}

/** "Mon" */
export function weekdayShort(date: string): string {
  return day(date).format('ddd');
}

export function dayOfMonth(date: string): number {
  return day(date).date();
}

export function monthTitle(date: string): string {
  return day(date).format('MMMM YYYY');
}

/** The first and last day of a window as the breadcrumb says them: "9 to 15 November", "26 October to 1 November", "10 November". */
export function rangeTitle(from: string, toExclusive: string): string {
  const last = addDays(toExclusive, -1);
  if (from === last) return day(from).format('D MMMM');
  const a = day(from);
  const b = day(last);
  if (a.month() === b.month() && a.year() === b.year()) return `${a.format('D')} to ${b.format('D MMMM')}`;
  return `${a.format('D MMMM')} to ${b.format('D MMMM')}`;
}

/** The calendar's title of the period shown, always with its year: "9 to 15 November 2026", "28 December 2026 to 3 January 2027", "10 November 2026". */
export function periodTitle(from: string, toExclusive: string): string {
  const last = addDays(toExclusive, -1);
  const a = day(from);
  const b = day(last);
  if (from === last) return a.format('D MMMM YYYY');
  if (a.year() !== b.year()) return `${a.format('D MMMM YYYY')} to ${b.format('D MMMM YYYY')}`;
  if (a.month() === b.month()) return `${a.format('D')} to ${b.format('D MMMM YYYY')}`;
  return `${a.format('D MMMM')} to ${b.format('D MMMM YYYY')}`;
}

/** The period's title in the forms that may fit, longest first: "30 November to 6 December 2026", "30 Nov – 6 Dec 2026", "30 Nov – 6 Dec" (a day: "10 November 2026", "10 Nov 2026", "10 Nov"). The bar picks the first that fits its width, so a title is never cut mid-word. */
export function periodTitles(from: string, toExclusive: string): string[] {
  const last = addDays(toExclusive, -1);
  const a = day(from);
  const b = day(last);
  const full = periodTitle(from, toExclusive);
  if (from === last) return [full, a.format('D MMM YYYY'), a.format('D MMM')];
  if (a.year() !== b.year()) return [full, `${a.format('D MMM YYYY')} – ${b.format('D MMM YYYY')}`, `${a.format('D MMM YY')} – ${b.format('D MMM YY')}`];
  return [full, `${a.format('D MMM')} – ${b.format('D MMM YYYY')}`, `${a.format('D MMM')} – ${b.format('D MMM')}`];
}

/** The month's title in the forms that may fit: "November 2026", "Nov 2026", "Nov". */
export function monthTitles(date: string): string[] {
  const d = day(date);
  return [d.format('MMMM YYYY'), d.format('MMM YYYY'), d.format('MMM')];
}

/** The title of the period on a phone, short enough for the bar: the month ("November 2026") when the days are in one month, else "30 Nov – 6 Dec" (with the years when they differ). */
export function phonePeriodTitle(from: string, toExclusive: string): string {
  const a = day(from);
  const b = day(addDays(toExclusive, -1));
  if (a.year() === b.year() && a.month() === b.month()) return a.format('MMMM YYYY');
  if (a.year() !== b.year()) return `${a.format('D MMM YYYY')} – ${b.format('D MMM YYYY')}`;
  return `${a.format('D MMM')} – ${b.format('D MMM')}`;
}

/** "Wed 11 Nov" */
export function dayLabel(date: string): string {
  return day(date).format('ddd D MMM');
}

/** "Tuesday 10 November" */
export function longDayLabel(date: string): string {
  return day(date).format('dddd D MMMM');
}

/** A day next to `today` in words for a sentence: "today", "tomorrow", "yesterday", else "on Tuesday 17 November". */
export function dayWords(date: string, today: string): string {
  const days = daysBetween(today, date);
  if (days === 0) return 'today';
  if (days === 1) return 'tomorrow';
  if (days === -1) return 'yesterday';
  return `on ${longDayLabel(date)}`;
}

/** The day an instant (RFC 3339 with offset) falls on in its own zone. */
export function dayOf(instant: string): string {
  return instant.slice(0, 10);
}

/** Minutes after midnight of the instant's own clock. */
export function minutesOf(instant: string): number {
  return Number(instant.slice(11, 13)) * 60 + Number(instant.slice(14, 16));
}

/** `HH:MM` of minutes after midnight, on the clock: 1440 is "00:00" (of the next day). */
export function clockOf(minutes: number): string {
  const m = ((minutes % 1440) + 1440) % 1440;
  return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
}

/** The wall time `minutes` after midnight of `date` (`2026-11-11T16:45:00`). Minutes past the day roll into the next: 1440 is 00:00 the next day, never "T24:00", which no server takes. */
export function wallAt(date: string, minutes: number): string {
  return `${addDays(date, Math.floor(minutes / 1440))}T${clockOf(minutes)}:00`;
}

/** "16:45" */
export function clock(instant: string): string {
  return instant.slice(11, 16);
}

/** "1 h 30", "45 min", "2 h" */
export function durationLabel(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m}`;
}

const FALLBACK_ZONE = 'Europe/Amsterdam';

const NOW_OPTIONS: Intl.DateTimeFormatOptions = { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' };
/** One checked formatter per zone: building one costs far more than using it, and render calls `nowIn` for every mail row and every compose key. */
const NOW_FORMATTERS = new Map<string, Intl.DateTimeFormat>();
const ZONES = new Map<string, string>();

/** A zone Intl accepts: an empty or unknown one (household not loaded yet) falls back instead of throwing "Invalid time zone". Checked once per zone. */
function usableZone(tz: string | undefined): string {
  if (!tz) return FALLBACK_ZONE;
  const kept = ZONES.get(tz);
  if (kept) return kept;
  let zone = FALLBACK_ZONE;
  try {
    NOW_FORMATTERS.set(tz, new Intl.DateTimeFormat('en-CA', { ...NOW_OPTIONS, timeZone: tz }));
    zone = tz;
  } catch {
    // An unknown zone keeps the fallback.
  }
  ZONES.set(tz, zone);
  return zone;
}

/** `tz` when Intl and dayjs can read it, else `fallback`: an event's zone from another client (Outlook's "Customized Time Zone") must never throw in a render. */
export function zoneOr(tz: string | undefined, fallback: string): string {
  return tz && usableZone(tz) === tz ? tz : fallback;
}

function nowFormatter(tz: string | undefined): Intl.DateTimeFormat {
  const zone = usableZone(tz);
  let formatter = NOW_FORMATTERS.get(zone);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat('en-CA', { ...NOW_OPTIONS, timeZone: zone });
    NOW_FORMATTERS.set(zone, formatter);
  }
  return formatter;
}

/** Now in the household's zone: the seed's moment in fixtures mode. */
export function nowIn(tz: string): { date: string; minutes: number } {
  if (fixtureMode()) return { date: H3_NOW.slice(0, 10), minutes: minutesOf(H3_NOW) };
  const parts = nowFormatter(tz).formatToParts(new Date());
  const get = (type: string) => parts.find((part) => part.type === type)?.value ?? '00';
  return { date: `${get('year')}-${get('month')}-${get('day')}`, minutes: Number(get('hour')) * 60 + Number(get('minute')) };
}

/** Now as an instant with the zone's offset (`2026-11-09T08:00:12+01:00`), what a typed line sends as `now`. */
export function nowInstant(tz: string): string {
  return fixtureMode() ? H3_NOW : dayjs().tz(usableZone(tz)).format();
}

/** "09:00 to 12:00" */
export function timeSpan(start: string, end: string): string {
  return `${clock(start)} to ${clock(end)}`;
}
