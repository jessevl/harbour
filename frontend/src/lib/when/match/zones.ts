/**
 * @file zones.ts
 * @description Time-zone phrases after a time: "9:00 New York time", "9am ET", "15:00 CET", "10:00 London time". The
 * typed clock is then that zone's own clock, and the event keeps the zone as its TZID. A city needs "time" after it; an
 * abbreviation needs a clock or an hour right before it, so ordinary words are left alone. CET and CEST are the household's
 * own zone when it is one of the Central European ones. Mirrors backend/internal/extract/when/match_zones.go.
 * Used by: index.ts.
 */
import type { Env } from '../env';
import { PRIO, type Candidate } from './candidate';

/** Folded words (space apart) to the zone they name. */
const CITIES: Record<string, string> = {
  'new york': 'America/New_York',
  eastern: 'America/New_York',
  'los angeles': 'America/Los_Angeles',
  'san francisco': 'America/Los_Angeles',
  pacific: 'America/Los_Angeles',
  chicago: 'America/Chicago',
  central: 'America/Chicago',
  toronto: 'America/Toronto',
  london: 'Europe/London',
  amsterdam: 'Europe/Amsterdam',
  berlin: 'Europe/Berlin',
  paris: 'Europe/Paris',
  madrid: 'Europe/Madrid',
  rome: 'Europe/Rome',
  brussels: 'Europe/Brussels',
  tokyo: 'Asia/Tokyo',
  singapore: 'Asia/Singapore',
  dubai: 'Asia/Dubai',
  sydney: 'Australia/Sydney',
};

const ABBREVIATIONS: Record<string, string> = {
  et: 'America/New_York',
  est: 'America/New_York',
  edt: 'America/New_York',
  ct: 'America/Chicago',
  cst: 'America/Chicago',
  cdt: 'America/Chicago',
  pt: 'America/Los_Angeles',
  pst: 'America/Los_Angeles',
  pdt: 'America/Los_Angeles',
  gmt: 'Europe/London',
  bst: 'Europe/London',
  utc: 'UTC',
};

/** Short names, taken only after "in" or after a clock at the end of the line. */
const SHORT: Record<string, string> = { ny: 'America/New_York', nyc: 'America/New_York', sf: 'America/Los_Angeles' };
/** Names of a region rather than a city: they are zones only with "time" after them ("9am Eastern time"), never bare at the end. */
const REGIONS = new Set(['eastern', 'central', 'pacific']);

const CENTRAL_EUROPE = new Set(['Europe/Amsterdam', 'Europe/Brussels', 'Europe/Berlin', 'Europe/Paris', 'Europe/Madrid', 'Europe/Rome', 'Europe/Vienna', 'Europe/Zurich', 'Europe/Stockholm', 'Europe/Copenhagen', 'Europe/Oslo', 'Europe/Prague', 'Europe/Warsaw']);

const isClock = (env: Env, i: number): boolean => {
  const t = env.tokens[i];
  return t !== undefined && (t.kind === 'time' || t.kind === 'number' || t.norm === 'am' || t.norm === 'pm');
};

function zoneAt(env: Env, i: number): Candidate | null {
  const tk = env.tokens;
  const w = tk[i]?.norm ?? '';
  const make = (end: number, tzid: string): Candidate => ({ kind: 'zone', start: i, end, lead: 0, prio: PRIO.zone, data: { t: 'zone', tzid } });
  if ((w === 'cet' || w === 'cest') && isClock(env, i - 1)) return make(i + 1, CENTRAL_EUROPE.has(env.ctx.tz) ? env.ctx.tz : 'Europe/Berlin');
  const abbr = ABBREVIATIONS[w];
  if (abbr !== undefined && isClock(env, i - 1)) return make(i + 1, abbr);
  for (const words of [2, 1]) {
    const name = tk.slice(i, i + words).map((t) => t.norm).join(' ');
    const city = Object.hasOwn(CITIES, name) ? CITIES[name] : undefined;
    if (city !== undefined && tk[i + words]?.norm === 'time') return make(i + words + 1, city);
  }
  return named(env, i);
}

/** A city (or NY, SF) said after "in" ("in New York"), or bare at the end of the line right after the clock ("15:00 to 16:00 New York"): the typed clock is that zone's. "in" goes with it out of the title. */
function named(env: Env, i: number): Candidate | null {
  const tk = env.tokens;
  const after = (to: number) => tk.slice(to).every((t) => t.kind === 'punct');
  for (const words of [2, 1]) {
    const name = tk.slice(i, i + words).map((t) => t.norm).join(' ');
    if (tk.length < i + words || name === '') continue;
    const tzid = Object.hasOwn(CITIES, name) ? CITIES[name] : Object.hasOwn(SHORT, name) ? SHORT[name] : undefined;
    if (tzid === undefined) continue;
    const make = (lead: number): Candidate => ({ kind: 'zone', start: i, end: i + words, lead, prio: PRIO.zone, data: { t: 'zone', tzid } });
    if (tk[i - 1]?.norm === 'in') return make(1);
    if (isClock(env, i - 1) && after(i + words) && !REGIONS.has(name)) return make(0);
  }
  return null;
}

export function matchZones(env: Env): Candidate[] {
  const out: Candidate[] = [];
  for (let i = 0; i < env.tokens.length; i++) {
    const c = zoneAt(env, i);
    if (c) out.push(c);
  }
  return out;
}
