/**
 * @file places.ts
 * @description Places after a connector. Known places (names and aliases from the household, the longest wins) are found
 * after at/bij/@ and also after in/op; free text is allowed only after at/bij/@ and runs to the next recognised span, so
 * it is added by select.ts once the other spans are chosen. The connector stays outside the span and leaves the title
 * with it. "thuis" or "Oma" without a connector is no place (rules 17, 18).
 * Used by: index.ts, select.ts.
 */
import type { Env } from '../env';
import { PLACE_FREE_CONNECTORS, PLACE_KNOWN_CONNECTORS } from '../lexicon';
import { tokenize } from '../tokenize';
import { PRIO, type Candidate } from './candidate';

interface Entry {
  norms: string[];
  ref: string;
}

function entries(env: Env): Entry[] {
  const out: Entry[] = [];
  for (const p of env.ctx.places) {
    for (const name of [p.name, ...p.aliases]) {
      const norms = tokenize(name).map((t) => t.norm);
      if (norms.length > 0) out.push({ norms, ref: p.ref });
    }
  }
  return out;
}

export function matchPlaces(env: Env): Candidate[] {
  const out: Candidate[] = [];
  const all = entries(env);
  for (let i = 0; i < env.tokens.length; i++) {
    const w = env.tokens[i]?.norm ?? '';
    if (!PLACE_FREE_CONNECTORS.has(w) && !PLACE_KNOWN_CONNECTORS.has(w)) continue;
    let best: Entry | null = null;
    for (const e of all) {
      if (e.norms.every((n, k) => env.tokens[i + 1 + k]?.norm === n) && (!best || e.norms.length > best.norms.length)) best = e;
    }
    if (best) {
      out.push({ kind: 'place', start: i + 1, end: i + 1 + best.norms.length, lead: 1, prio: PRIO.place, data: { t: 'place', ref: best.ref } });
    }
  }
  return out;
}
