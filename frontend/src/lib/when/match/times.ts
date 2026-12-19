/**
 * @file times.ts
 * @description Time phrases: clock forms (16:45, 16.45, 4pm, 4:45pm, 16u, 16 uur, half vijf), a bare hour after "at"
 * or "om" ("at 5" is 17:00), ranges with "to" or "tot", qualifiers (at, from, vanaf, around, rond, by, uiterlijk) kept
 * inside the span, "all day" / "hele dag", and durations ("for 2 hours", "2 uur lang"), each its own span. A "tot" before
 * a date is an until, so it ends no range (rule 11).
 * Used by: index.ts.
 */
import type { Env } from '../env';
import { DURATION_UNITS, NUMBER_WORDS, RANGE_SEPARATORS, TIME_QUALIFIERS } from '../lexicon';
import { PRIO, type Candidate } from './candidate';
import { parseDateAt } from './dates';

interface Atom {
  end: number;
  minutes: number;
}

/** A bare hour 1..7 means the afternoon: "at 5" is 17:00, "half vijf" is 16:30. */
function afternoon(h: number): number {
  return h >= 1 && h <= 7 ? h + 12 : h;
}

function numberAt(env: Env, i: number): number | null {
  const t = env.tokens[i];
  if (!t) return null;
  if (t.kind === 'number') return parseInt(t.text, 10);
  return NUMBER_WORDS.get(t.norm) ?? null;
}

const CLOCK = /^(\d{1,2})(?:[:.](\d{2}))?([ap]m)?$/i;
const HOUR_U = /^(\d{1,2})u$/i;

function atomAt(env: Env, i: number, bare: boolean): Atom | null {
  const t = env.tokens[i];
  if (!t) return null;
  if (t.kind === 'time') {
    const m = CLOCK.exec(t.text);
    if (m) {
      let h = parseInt(m[1] ?? '0', 10);
      const min = m[2] === undefined ? 0 : parseInt(m[2], 10);
      const ampm = m[3]?.toLowerCase();
      if (ampm) {
        if (h < 1 || h > 12) return null;
        h = ampm === 'pm' ? (h === 12 ? 12 : h + 12) : h === 12 ? 0 : h;
      }
      return h > 23 || min > 59 ? null : { end: i + 1, minutes: h * 60 + min };
    }
    const u = HOUR_U.exec(t.text);
    const hu = u ? parseInt(u[1] ?? '0', 10) : 99;
    return hu <= 23 ? { end: i + 1, minutes: hu * 60 } : null;
  }
  if (t.kind === 'number') {
    const h = parseInt(t.text, 10);
    const next = env.tokens[i + 1]?.norm;
    if (next === 'am' || next === 'pm') {
      if (h < 1 || h > 12) return null;
      return { end: i + 2, minutes: (next === 'pm' ? (h === 12 ? 12 : h + 12) : h === 12 ? 0 : h) * 60 };
    }
    if (next === 'uur' && h >= 0 && h <= 24 && env.tokens[i + 2]?.norm !== 'lang') return { end: i + 2, minutes: (h === 24 ? 0 : afternoon(h)) * 60 };
    if (bare && h >= 1 && h <= 24) return { end: i + 1, minutes: (h === 24 ? 0 : afternoon(h)) * 60 };
    return null;
  }
  if (t.norm === 'half') {
    const h = numberAt(env, i + 1);
    if (h === null || h < 1 || h > 12) return null;
    const hour = h === 1 ? 12 : afternoon(h - 1);
    return { end: i + 2, minutes: hour * 60 + 30 };
  }
  return null;
}

function durationAt(env: Env, i: number): Candidate | null {
  const t = env.tokens[i];
  if (!t) return null;
  const forward = t.norm === 'for';
  const n = numberAt(env, forward ? i + 1 : i);
  const unit = DURATION_UNITS.get(env.tokens[forward ? i + 2 : i + 1]?.norm ?? '');
  if (n === null || unit === undefined || n < 1 || n > 99) return null;
  if (!forward && env.tokens[i + 2]?.norm !== 'lang') return null;
  return { kind: 'time', start: i, end: i + 3, lead: 0, prio: PRIO.time, data: { t: 'duration', minutes: n * unit } };
}

function timeAt(env: Env, i: number): Candidate | null {
  const t = env.tokens[i];
  if (!t) return null;
  if ((t.norm === 'all' && env.tokens[i + 1]?.norm === 'day') || (t.norm === 'hele' && env.tokens[i + 1]?.norm === 'dag')) {
    return { kind: 'time', start: i, end: i + 2, lead: 0, prio: PRIO.time, data: { t: 'time', start: null, end: null, hint: '', allDay: true } };
  }
  const q = TIME_QUALIFIERS.get(t.norm);
  const first = q ? atomAt(env, i + 1, q.bare) : atomAt(env, i, false);
  if (!first) return null;
  let end = first.end;
  let endMin: number | null = null;
  const sep = env.tokens[end];
  if (sep && RANGE_SEPARATORS.has(sep.norm) && !parseDateAt(env, end + 1)) {
    const second = atomAt(env, end + 1, false);
    if (second) {
      end = second.end;
      endMin = second.minutes;
    }
  }
  return { kind: 'time', start: i, end, lead: 0, prio: PRIO.time, data: { t: 'time', start: first.minutes, end: endMin, hint: q?.hint ?? '', allDay: false } };
}

export function matchTimes(env: Env): Candidate[] {
  const out: Candidate[] = [];
  for (let i = 0; i < env.tokens.length; i++) {
    const d = durationAt(env, i);
    if (d) out.push(d);
    const c = timeAt(env, i);
    if (c) out.push(c);
  }
  return out;
}
