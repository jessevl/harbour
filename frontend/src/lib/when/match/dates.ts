/**
 * @file dates.ts
 * @description Date phrases: today, tomorrow, "day after tomorrow", "in 3 days", tonight, weekdays (this, next, bare),
 * day-month forms in either order, dd/mm and dd-mm-yyyy, and "the 20th". A weekday followed by a day-month is that date,
 * flagged when the weekday disagrees. Weeks start on Monday, so "next monday" on a Sunday is the next day. A day and month
 * already past more than 45 days mean next year. Used by repeats.ts ("until 18 December") and times.ts (a "tot" before a date is no range).
 * Used by: index.ts, match/times.ts, match/repeats.ts.
 */
import { civilFromDays, daysFromCivil, daysInMonth, weekdayOf } from '../civil';
import type { Env } from '../env';
import { DAY_WORDS, MONTHS, WEEK_WORDS, WEEKDAYS } from '../lexicon';
import { PRIO, type Candidate, type DateData } from './candidate';

export interface DateMatch {
  end: number;
  data: DateData;
}

function plain(days: number, extra: Partial<DateData> = {}): DateData {
  return { t: 'date', days, ordinalDay: null, mismatch: false, word: null, bareWd: null, ...extra };
}

/** The date of weekday `wd` ("next" means in the week after this one, which starts on Monday). */
export function weekdayDate(env: Env, wd: number, next: boolean): number {
  if (!next && env.view !== null) return env.view + ((wd - weekdayOf(env.view) + 7) % 7);
  const todayWd = weekdayOf(env.today);
  if (next) return env.today - todayWd + 7 + wd;
  return env.today + ((wd - todayWd + 7) % 7);
}

function dayOf(env: Env, i: number): number | null {
  const t = env.tokens[i];
  if (!t || (t.kind !== 'number' && t.kind !== 'ordinal')) return null;
  const n = parseInt(t.text, 10);
  return n >= 1 && n <= 31 ? n : null;
}

function resolveDayMonth(env: Env, d: number, m: number, explicitYear: number | null): number | null {
  const year = explicitYear ?? civilFromDays(env.today).y;
  if (d > daysInMonth(year, m)) return null;
  const days = daysFromCivil(year, m, d);
  // A date that passed in the last 45 days stays this year ("11 nov" on 30 November), the view says so; older ones mean next year.
  if (explicitYear !== null || days >= env.today || (env.typed && days >= env.today - 45)) return days;
  return d > daysInMonth(year + 1, m) ? null : daysFromCivil(year + 1, m, d);
}

function yearAt(env: Env, i: number): number | null {
  const t = env.tokens[i];
  if (!t || t.kind !== 'number' || t.text.length !== 4) return null;
  const y = parseInt(t.text, 10);
  return y >= 2000 && y <= 2199 ? y : null;
}

/** "13 November [2027]" or "November 13". */
function dayMonthAt(env: Env, i: number): { end: number; days: number } | null {
  const a = env.tokens[i];
  if (!a) return null;
  const d1 = dayOf(env, i);
  const m1 = MONTHS.get(env.tokens[i + 1]?.norm ?? '');
  if (d1 !== null && m1 !== undefined && env.tokens[i + 1]?.kind === 'word') {
    const y = yearAt(env, i + 2);
    const days = resolveDayMonth(env, d1, m1, y);
    return days === null ? null : { end: i + 2 + (y === null ? 0 : 1), days };
  }
  const m2 = MONTHS.get(a.norm);
  const d2 = dayOf(env, i + 1);
  if (a.kind === 'word' && m2 !== undefined && d2 !== null) {
    const days = resolveDayMonth(env, d2, m2, null);
    return days === null ? null : { end: i + 2, days };
  }
  return null;
}

function dateNumAt(env: Env, i: number): DateMatch | null {
  const t = env.tokens[i];
  if (!t) return null;
  const parts = t.text.split(/[/-]/).map(Number);
  const d = parts[0] ?? 0;
  const m = parts[1] ?? 0;
  if (m < 1 || m > 12 || d < 1) return null;
  const days = resolveDayMonth(env, d, m, parts[2] ?? null);
  return days === null ? null : { end: i + 1, data: plain(days) };
}

/** The next date with day-of-month `d`, this month or after. */
function ordinalDate(env: Env, d: number): number | null {
  const { y: y0, m: m0 } = civilFromDays(env.today);
  let y = y0;
  let m = m0;
  for (let k = 0; k < 14; k++) {
    if (d <= daysInMonth(y, m) && daysFromCivil(y, m, d) >= env.today) return daysFromCivil(y, m, d);
    m++;
    if (m > 12) {
      m = 1;
      y++;
    }
  }
  return null;
}

export function parseDateAt(env: Env, i: number): DateMatch | null {
  const tk = env.tokens;
  const t = tk[i];
  if (!t) return null;
  const n = t.norm;
  if (t.kind === 'datenum') return dateNumAt(env, i);
  if (t.kind === 'word') {
    if (n === 'today' || n === 'vandaag') return { end: i + 1, data: plain(env.today, { word: 'today' }) };
    if (n === 'tonight' || n === 'vanavond') return { end: i + 1, data: plain(env.today, { word: 'tonight' }) };
    if (n === 'tomorrow' || n === 'morgen') return { end: i + 1, data: plain(env.today + 1) };
    if (n === 'overmorgen') return { end: i + 1, data: plain(env.today + 2) };
    if (n === 'day' && tk[i + 1]?.norm === 'after' && tk[i + 2]?.norm === 'tomorrow') return { end: i + 3, data: plain(env.today + 2) };
    if ((n === 'in' || n === 'over') && tk[i + 1]?.kind === 'number') {
      const count = parseInt(tk[i + 1]?.text ?? '0', 10);
      const unit = tk[i + 2]?.norm ?? '';
      if (count > 100000) return null;
      if (DAY_WORDS.has(unit)) return { end: i + 3, data: plain(env.today + count) };
      if (WEEK_WORDS.has(unit)) return { end: i + 3, data: plain(env.today + 7 * count) };
      return null;
    }
    if (n === 'the' && tk[i + 1]?.kind === 'ordinal') {
      const d = dayOf(env, i + 1);
      const days = d === null ? null : ordinalDate(env, d);
      return d === null || days === null ? null : { end: i + 2, data: plain(days, { ordinalDay: d }) };
    }
    const qualifier = n === 'next' || n === 'volgende' ? 'next' : n === 'this' || n === 'aanstaande' ? 'this' : null;
    const wd = WEEKDAYS.get(qualifier ? (tk[i + 1]?.norm ?? '') : n);
    if (wd !== undefined) {
      const at = qualifier ? i + 1 : i;
      const dm = qualifier ? null : dayMonthAt(env, at + 1);
      if (dm) return { end: dm.end, data: plain(dm.days, { mismatch: weekdayOf(dm.days) !== wd }) };
      return { end: at + 1, data: plain(weekdayDate(env, wd, qualifier === 'next'), { bareWd: wd }) };
    }
  }
  const dm = dayMonthAt(env, i);
  if (dm) return { end: dm.end, data: plain(dm.days) };
  return null;
}

export function matchDates(env: Env): Candidate[] {
  const out: Candidate[] = [];
  for (let i = 0; i < env.tokens.length; i++) {
    const m = parseDateAt(env, i);
    if (m) out.push({ kind: 'date', start: i, end: m.end, lead: 0, prio: PRIO.date, data: m.data });
  }
  return out;
}
