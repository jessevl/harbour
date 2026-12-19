/**
 * @file rruleEdit.ts
 * @description The pure half of editing a repeat: an RRULE value read into the few things the panel lets a person change (every N days, weeks, months or years; the weekdays of a weekly repeat; a monthly repeat on the day of the month or on the nth weekday; an end by date or by count), and built back. A rule with parts the panel does not model (BYSETPOS, BYYEARDAY, several month days, an hourly frequency) reads as `other`: the panel shows it in words and leaves it alone. The stored rule is only replaced when the person changes the field, so an untouched rule keeps every part it had. UNTIL follows the start: a DATE for an all-day event, the end of that day in the event's zone as UTC for a timed one.
 * Used by: the repeat field, the event panel and the new event panel.
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';

dayjs.extend(utc);
dayjs.extend(timezone);

export type RepeatFreq = 'DAILY' | 'WEEKLY' | 'MONTHLY' | 'YEARLY';

/** How a monthly repeat finds its day: the same day of the month, or the nth weekday (1 to 4, or -1 for the last). */
export type MonthlyBy = { kind: 'day' } | { kind: 'weekday'; n: number };

export type RepeatEnd = { kind: 'never' } | { kind: 'until'; day: string } | { kind: 'count'; count: number };

export interface RepeatRule {
  freq: RepeatFreq;
  interval: number;
  /** The weekdays of a weekly repeat, as RRULE codes in week order (Monday first). */
  weekdays: string[];
  monthly: MonthlyBy;
  end: RepeatEnd;
}

export type ParsedRepeat = { kind: 'none' } | { kind: 'rule'; rule: RepeatRule } | { kind: 'other' };

/** Weekday codes, Monday first. */
export const WEEKDAY_CODES = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'] as const;
export const WEEKDAY_NAMES: Record<string, string> = { MO: 'Monday', TU: 'Tuesday', WE: 'Wednesday', TH: 'Thursday', FR: 'Friday', SA: 'Saturday', SU: 'Sunday' };

const FREQS: readonly string[] = ['DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'];
const KNOWN = new Set(['FREQ', 'INTERVAL', 'BYDAY', 'BYMONTHDAY', 'BYMONTH', 'COUNT', 'UNTIL', 'WKST']);

/** The weekday code of a day ("2026-11-11" is "WE"). */
export function weekdayOf(day: string): string {
  return WEEKDAY_CODES[(new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7] ?? 'MO';
}

/** Which weekday of its month a day is: 1 to 5, counted from the start. */
export function nthOf(day: string): number {
  return Math.ceil(Number(day.slice(8, 10)) / 7);
}

/** True when no later day of the month has the same weekday. */
export function isLastWeekday(day: string): boolean {
  return dayjs.utc(day).add(7, 'day').month() !== dayjs.utc(day).month();
}

/** A new repeat of `freq`, starting on `day`, that never ends. */
export function freshRule(freq: RepeatFreq, day: string): RepeatRule {
  return { freq, interval: 1, weekdays: [weekdayOf(day)], monthly: { kind: 'day' }, end: { kind: 'never' } };
}

function untilDay(value: string, tzid: string): string | null {
  if (!/^\d{8}(T\d{6}Z?)?$/.test(value)) return null;
  const iso = `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6, 8)}`;
  if (!value.endsWith('Z')) return iso;
  return dayjs.utc(`${iso}T${value.slice(9, 11)}:${value.slice(11, 13)}:${value.slice(13, 15)}`).tz(tzid).format('YYYY-MM-DD');
}

/** Reads an RRULE value (without `RRULE:`). `tzid` is the zone a UTC UNTIL is read in. */
export function parseRule(rrule: string, tzid: string): ParsedRepeat {
  const text = rrule.trim();
  if (text === '') return { kind: 'none' };
  const parts: Record<string, string> = {};
  for (const part of text.split(';')) {
    const [key, value] = part.split('=');
    if (!key || value === undefined) return { kind: 'other' };
    parts[key.toUpperCase()] = value;
  }
  const freq = parts.FREQ ?? '';
  if (!FREQS.includes(freq) || Object.keys(parts).some((key) => !KNOWN.has(key))) return { kind: 'other' };
  const interval = parts.INTERVAL === undefined ? 1 : Number(parts.INTERVAL);
  if (!Number.isInteger(interval) || interval < 1) return { kind: 'other' };
  if (parts.COUNT !== undefined && parts.UNTIL !== undefined) return { kind: 'other' };

  const days = (parts.BYDAY ?? '').split(',').filter(Boolean);
  let weekdays: string[] = [];
  let monthly: MonthlyBy = { kind: 'day' };
  if (freq === 'WEEKLY') {
    if (days.some((d) => !(WEEKDAY_CODES as readonly string[]).includes(d))) return { kind: 'other' };
    weekdays = WEEKDAY_CODES.filter((d) => days.includes(d));
  } else if (days.length > 0) {
    // Only a monthly repeat on the nth weekday (2TU, -1FR) has a BYDAY the panel can show.
    const match = /^(-1|[1-4])(MO|TU|WE|TH|FR|SA|SU)$/.exec(days[0] ?? '');
    if (freq !== 'MONTHLY' || days.length !== 1 || !match || parts.BYMONTHDAY !== undefined) return { kind: 'other' };
    monthly = { kind: 'weekday', n: Number(match[1]) };
  }
  if (parts.BYMONTHDAY !== undefined && (freq !== 'MONTHLY' || !/^\d{1,2}$/.test(parts.BYMONTHDAY))) return { kind: 'other' };
  if (parts.BYMONTH !== undefined && (freq !== 'YEARLY' || !/^\d{1,2}$/.test(parts.BYMONTH))) return { kind: 'other' };

  let end: RepeatEnd = { kind: 'never' };
  if (parts.COUNT !== undefined) {
    const count = Number(parts.COUNT);
    if (!Number.isInteger(count) || count < 1) return { kind: 'other' };
    end = { kind: 'count', count };
  } else if (parts.UNTIL !== undefined) {
    const day = untilDay(parts.UNTIL, tzid);
    if (!day) return { kind: 'other' };
    end = { kind: 'until', day };
  }
  return { kind: 'rule', rule: { freq: freq as RepeatFreq, interval, weekdays, monthly, end } };
}

export interface BuildContext {
  /** The day the series starts on (or the occurrence the panel shows): the weekday and the nth weekday come from it. */
  day: string;
  allDay: boolean;
  /** The zone the event keeps its times in. */
  tzid: string;
}

/** The UNTIL value for the last day: a DATE for an all-day event, else the end of that day in the event's zone, in UTC. */
export function untilValue(day: string, ctx: Pick<BuildContext, 'allDay' | 'tzid'>): string {
  if (ctx.allDay) return day.replaceAll('-', '');
  return dayjs.tz(`${day}T23:59:59`, ctx.tzid).utc().format('YYYYMMDD[T]HHmmss[Z]');
}

/** Builds the RRULE value; an empty string is "does not repeat". */
export function buildRule(rule: RepeatRule | null, ctx: BuildContext): string {
  if (!rule) return '';
  const parts = [`FREQ=${rule.freq}`];
  if (rule.interval > 1) parts.push(`INTERVAL=${rule.interval}`);
  if (rule.freq === 'WEEKLY') {
    const chosen = rule.weekdays.length > 0 ? rule.weekdays : [weekdayOf(ctx.day)];
    parts.push(`BYDAY=${WEEKDAY_CODES.filter((d) => chosen.includes(d)).join(',')}`);
  }
  if (rule.freq === 'MONTHLY' && rule.monthly.kind === 'weekday') parts.push(`BYDAY=${rule.monthly.n}${weekdayOf(ctx.day)}`);
  if (rule.end.kind === 'count') parts.push(`COUNT=${Math.max(1, Math.floor(rule.end.count))}`);
  if (rule.end.kind === 'until') parts.push(`UNTIL=${untilValue(rule.end.day < ctx.day ? ctx.day : rule.end.day, ctx)}`);
  return parts.join(';');
}
