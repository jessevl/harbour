/**
 * @file select.ts
 * @description Picks the spans: candidates that need a partner are dropped (an until or term phrase without a repeat,
 * a duration without a start time), the rest are taken longest first and then by priority (calendar phrase, place,
 * repeat, date, time, person) without overlap. A second pass keeps one of each single-valued role, and a free-text place
 * ("at the office") is added last, running to the next chosen span.
 * Used by: index.ts.
 */
import type { Env } from './env';
import { PLACE_FREE_CONNECTORS } from './lexicon';
import { PRIO, type Candidate } from './match/candidate';

const SINGLE = new Set(['date', 'time', 'duration', 'repeat', 'until', 'term', 'calendar', 'place', 'zone']);

function prefilter(cands: Candidate[]): Candidate[] {
  const hasRepeat = cands.some((c) => c.data.t === 'repeat');
  const hasStart = cands.some((c) => c.data.t === 'time' && c.data.start !== null);
  return cands.filter((c) => {
    if (c.data.t === 'until' || c.data.t === 'term') return hasRepeat;
    if (c.data.t === 'duration') return hasStart;
    return true;
  });
}

function take(n: number, cands: Candidate[]): Candidate[] {
  const taken: boolean[] = new Array<boolean>(n).fill(false);
  const sorted = [...cands].sort((a, b) => b.end - b.start - (a.end - a.start) || a.prio - b.prio || a.start - b.start);
  const kept: Candidate[] = [];
  for (const c of sorted) {
    let free = true;
    for (let k = c.start - c.lead; k < c.end && free; k++) if (taken[k]) free = false;
    if (!free) continue;
    for (let k = c.start - c.lead; k < c.end; k++) taken[k] = true;
    kept.push(c);
  }
  return kept.sort((a, b) => a.start - b.start);
}

export function selectCandidates(env: Env, all: Candidate[]): Candidate[] {
  const n = env.tokens.length;
  const first = take(n, prefilter(all));
  const seen = new Set<string>();
  const unique = first.filter((c) => {
    if (!SINGLE.has(c.data.t)) return true;
    if (seen.has(c.data.t)) return false;
    seen.add(c.data.t);
    return true;
  });
  if (unique.some((c) => c.data.t === 'place')) return unique;
  const taken: boolean[] = new Array<boolean>(n).fill(false);
  for (const c of unique) for (let k = c.start - c.lead; k < c.end; k++) taken[k] = true;
  for (let i = 0; i < n; i++) {
    if (taken[i] || !PLACE_FREE_CONNECTORS.has(env.tokens[i]?.norm ?? '')) continue;
    let j = i + 1;
    while (j < n && !taken[j]) j++;
    if (j === i + 1) continue;
    unique.push({ kind: 'place', start: i + 1, end: j, lead: 1, prio: PRIO.place, data: { t: 'place', ref: null } });
    break;
  }
  return unique.sort((a, b) => a.start - b.start);
}
