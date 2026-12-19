/**
 * @file derive.ts
 * @description Turns the chosen spans into fields: start and end (a time with no date is today, or tomorrow when it has
 * passed; an explicit "today" keeps a past time and warns), the first occurrence of a repeat, the RRULE (parts in the order
 * FREQ, INTERVAL, BYDAY, BYMONTHDAY), who it is for in household order, and the calendar.
 * Used by: index.ts.
 */
import { civilFromDays, daysFromCivil, daysInMonth, fmtDate, fmtDateTime, weekdayOf } from './civil';
import type { Env } from './env';
import type { Candidate, DateData, DurationData, ForData, PlaceData, RepeatData, TimeData, ZoneData } from './match/candidate';
import type { WhenParse, WhenWarning } from './types';

const CODES = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'];

function find<T extends Candidate['data']>(sel: Candidate[], t: T['t']): T | null {
  const c = sel.find((x) => x.data.t === t);
  return c ? (c.data as T) : null;
}

export function rruleOf(r: RepeatData, ordinalDay: number | null): string {
  let s = `FREQ=${r.freq}`;
  if (r.interval > 1) s += `;INTERVAL=${r.interval}`;
  if (r.wds.length > 0) s += `;BYDAY=${r.wds.map((w) => (r.nth === null ? '' : String(r.nth)) + (CODES[w] ?? 'MO')).join(',')}`;
  else if (r.freq === 'MONTHLY' && ordinalDay !== null) s += `;BYMONTHDAY=${ordinalDay}`;
  return s;
}

/** The first date on or after `from` that fits the repeat. */
function firstOccurrence(r: RepeatData, from: number): number {
  if (r.freq === 'WEEKLY' && r.wds.length > 0) {
    const wd = weekdayOf(from);
    return from + Math.min(...r.wds.map((w) => (w - wd + 7) % 7));
  }
  if (r.freq === 'MONTHLY' && r.nth !== null && r.wds.length > 0) {
    const w = r.wds[0] ?? 0;
    const { y: y0, m: m0 } = civilFromDays(from);
    let y = y0;
    let m = m0;
    for (let k = 0; k < 14; k++) {
      const dim = daysInMonth(y, m);
      const first = daysFromCivil(y, m, 1);
      const day = r.nth > 0 ? first + ((w - weekdayOf(first) + 7) % 7) + 7 * (r.nth - 1) : daysFromCivil(y, m, dim) - ((weekdayOf(daysFromCivil(y, m, dim)) - w + 7) % 7);
      if (day >= from && day < first + dim) return day;
      m++;
      if (m > 12) {
        m = 1;
        y++;
      }
    }
  }
  return from;
}

function personOrder(env: Env, ids: Set<string>): string[] {
  const out = env.ctx.people.filter((p) => ids.has(p.id)).map((p) => p.id);
  for (const id of ids) if (!out.includes(id)) out.push(id);
  return out;
}

export type Fields = Omit<WhenParse, 'title' | 'spans' | 'guests'>;

export function derive(env: Env, sel: Candidate[]): Fields {
  const date = find<DateData>(sel, 'date');
  const time = find<TimeData>(sel, 'time');
  const dur = find<DurationData>(sel, 'duration');
  const rep = find<RepeatData>(sel, 'repeat');
  const warnings: WhenWarning[] = [];

  let startMin = time?.start ?? null;
  let hint = time?.hint ?? '';
  if (startMin === null && date?.word === 'tonight' && !time?.allDay) {
    startMin = 19 * 60;
    hint = 'around';
  }
  const allDay = time?.allDay === true || (startMin === null && (date !== null || rep !== null));
  if (allDay) startMin = null;

  let days: number | null = null;
  const timeStillAhead = startMin === null || startMin > env.nowMin;
  if (rep && !date) days = firstOccurrence(rep, env.today + (timeStillAhead ? 0 : 1));
  else if (date) {
    days = date.days;
    if (startMin !== null && date.days === env.today && startMin <= env.nowMin) {
      if (date.bareWd !== null) days += 7;
      else if (date.word === 'today' && startMin < env.nowMin) warnings.push('past-time');
    }
  } else if (startMin !== null) days = env.today + (timeStillAhead ? 0 : 1);
  else if (allDay) days = env.today;
  if (date?.mismatch) warnings.unshift('weekday-mismatch');

  let endMin = time?.end ?? null;
  if (endMin === null && dur && startMin !== null) endMin = startMin + dur.minutes;
  let endDays = days;
  if (days !== null && endMin !== null && startMin !== null) {
    if (endMin >= 1440) {
      endDays = days + Math.floor(endMin / 1440);
      endMin %= 1440;
    } else if (endMin <= startMin) endDays = days + 1;
  }

  const ordinal = date?.ordinalDay ?? null;
  const until = find<{ t: 'until'; days: number }>(sel, 'until');
  const repeat = rep
    ? { rrule: rruleOf(rep, ordinal), until: until ? fmtDate(until.days) : null, termOnly: sel.some((c) => c.data.t === 'term') }
    : null;

  const ids = new Set<string>();
  let withAuthor = false;
  for (const c of sel) {
    if (c.data.t !== 'for') continue;
    const d: ForData = c.data;
    d.ids.forEach((id) => ids.add(id));
    withAuthor ||= d.withAuthor;
  }
  if (withAuthor) ids.add(env.ctx.author);
  const forIds = personOrder(env, ids);

  const placeC = sel.find((c) => c.data.t === 'place');
  const placeData = placeC?.data as PlaceData | undefined;
  const placeText = placeC ? env.text.slice(env.tokens[placeC.start]?.start ?? 0, env.tokens[placeC.end - 1]?.end ?? 0) : '';
  const place = placeData ? { ref: placeData.ref, text: placeText } : null;
  const explicit = find<{ t: 'calendar'; calendar: 'family' | 'personal' }>(sel, 'calendar');
  const alone = forIds.length === 0 || (forIds.length === 1 && forIds[0] === env.ctx.author);

  return {
    for: forIds,
    start: days === null ? null : startMin === null ? fmtDate(days) : fmtDateTime(days, startMin),
    end: days === null || allDay || endMin === null || endDays === null ? null : fmtDateTime(endDays, endMin),
    allDay,
    tzid: find<ZoneData>(sel, 'zone')?.tzid ?? env.ctx.tz,
    repeat,
    place,
    calendar: explicit ? explicit.calendar : alone ? 'personal' : 'family',
    timeHint: hint === '' ? null : hint,
    warnings,
  };
}
