/**
 * @file repeats.ts
 * @description Repeat phrases: "every wed", "every other wed", "every mon and wed", "every last friday", "every day /
 * weekday / month / year", "elke woensdag", "om de (twee) week(en) [weekday]", one-word forms (weekly, jaarlijks,
 * doordeweeks), "until/tot <date>" and the term-time phrases. A weekday after "om de week" joins the repeat span, and
 * "and"/"en" between weekdays joins weekdays, not people (rules 9, 10). Term phrases only count when a repeat exists.
 * Used by: index.ts.
 */
import type { Env } from '../env';
import {
  AND_WORDS,
  EVERY_WORDS,
  ORDINAL_WORDS,
  NUMBER_WORDS,
  REPEAT_WORDS,
  TERM_PHRASES,
  UNIT_AFTER_EVERY,
  UNTIL_WORDS,
  WEEK_WORDS,
  WEEKDAYS,
  type Freq,
} from '../lexicon';
import { PRIO, type Candidate } from './candidate';
import { parseDateAt } from './dates';

function repeat(start: number, end: number, freq: Freq, interval: number, wds: number[], nth: number | null): Candidate {
  return { kind: 'repeat', start, end, lead: 0, prio: PRIO.repeat, data: { t: 'repeat', freq, interval, wds, nth } };
}

/** "wed", "mon and wed", "mon, wed and fri". */
function weekdayList(env: Env, i: number): { end: number; wds: number[] } | null {
  const first = WEEKDAYS.get(env.tokens[i]?.norm ?? '');
  if (first === undefined) return null;
  const wds = [first];
  let j = i + 1;
  while (AND_WORDS.has(env.tokens[j]?.norm ?? '')) {
    const next = WEEKDAYS.get(env.tokens[j + 1]?.norm ?? '');
    if (next === undefined) break;
    if (!wds.includes(next)) wds.push(next);
    j += 2;
  }
  return { end: j, wds };
}

function everyAt(env: Env, i: number): Candidate | null {
  const tk = env.tokens;
  const after = tk[i + 1]?.norm ?? '';
  if (after === 'other') {
    const list = weekdayList(env, i + 2);
    if (list) return repeat(i, list.end, 'WEEKLY', 2, list.wds, null);
    if (WEEK_WORDS.has(tk[i + 2]?.norm ?? '')) {
      const joined = weekdayList(env, i + 3);
      return repeat(i, joined ? joined.end : i + 3, 'WEEKLY', 2, joined ? joined.wds : [], null);
    }
    return null;
  }
  const nth = ORDINAL_WORDS.get(after);
  const nthWd = nth === undefined ? undefined : WEEKDAYS.get(tk[i + 2]?.norm ?? '');
  if (nth !== undefined && nthWd !== undefined) return repeat(i, i + 3, 'MONTHLY', 1, [nthWd], nth);
  const list = weekdayList(env, i + 1);
  if (list) return repeat(i, list.end, 'WEEKLY', 1, list.wds, null);
  const unit = UNIT_AFTER_EVERY.get(after);
  if (unit) return repeat(i, i + 2, unit.freq, 1, unit.weekdays ? [0, 1, 2, 3, 4] : [], null);
  const every = tk[i + 1]?.kind === 'number' ? parseInt(tk[i + 1]?.text ?? '0', 10) : 0;
  if (every >= 1 && every <= 99 && WEEK_WORDS.has(tk[i + 2]?.norm ?? '')) return repeat(i, i + 3, 'WEEKLY', every, [], null);
  return null;
}

/** "om de week [weekday]", "om de twee weken [weekday]". */
function everyOtherAt(env: Env, i: number): Candidate | null {
  const tk = env.tokens;
  if (tk[i]?.norm !== 'om' || tk[i + 1]?.norm !== 'de') return null;
  let j = i + 2;
  let interval = 1;
  if (!WEEK_WORDS.has(tk[j]?.norm ?? '')) {
    const n = tk[j]?.kind === 'number' ? parseInt(tk[j]?.text ?? '1', 10) : NUMBER_WORDS.get(tk[j]?.norm ?? '');
    if (n === undefined || n < 2 || n > 99 || !WEEK_WORDS.has(tk[j + 1]?.norm ?? '')) return null;
    interval = n;
    j++;
  }
  if (interval === 1) interval = 2;
  j++;
  const joined = weekdayList(env, j);
  return repeat(i, joined ? joined.end : j, 'WEEKLY', interval, joined ? joined.wds : [], null);
}

function termAt(env: Env, i: number): Candidate | null {
  for (const phrase of TERM_PHRASES) {
    if (phrase.every((w, k) => env.tokens[i + k]?.norm === w)) {
      return { kind: 'repeat', start: i, end: i + phrase.length, lead: 0, prio: PRIO.repeat, data: { t: 'term' } };
    }
  }
  return null;
}

export function matchRepeats(env: Env): Candidate[] {
  const out: Candidate[] = [];
  for (let i = 0; i < env.tokens.length; i++) {
    const w = env.tokens[i]?.norm ?? '';
    const c = EVERY_WORDS.has(w) ? everyAt(env, i) : everyOtherAt(env, i);
    if (c) out.push(c);
    const word = REPEAT_WORDS.get(w);
    if (word) out.push(repeat(i, i + 1, word.freq, 1, word.weekdays ? [0, 1, 2, 3, 4] : [], null));
    if (UNTIL_WORDS.has(w)) {
      const d = parseDateAt(env, i + 1);
      if (d) out.push({ kind: 'repeat', start: i, end: d.end, lead: 0, prio: PRIO.repeat, data: { t: 'until', days: d.data.days } });
    }
    const term = termAt(env, i);
    if (term) out.push(term);
  }
  return out;
}
