/**
 * @file people.ts
 * @description Who an entry is for: household names (also as possessives, "Tim's"), names joined by and/en/comma, group
 * words ("group 5", "groep 5" are the kids of that group), "the kids", and everyone ("family" as a word, even first,
 * "iedereen", "het gezin"). The connectors with/met and for/voor stay outside the span and leave the title with it; "with"
 * adds the author. A connector before something that is not a person is left in the title (rule 8).
 * Used by: index.ts.
 */
import type { Env } from '../env';
import { AND_WORDS, CALENDAR_WORDS, DETERMINERS, EVERYONE_WORDS, FOR_WORDS, GROUP_WORDS, KIDS_WORDS, WITH_WORDS } from '../lexicon';
import { fold } from '../normalize';
import { tokenize } from '../tokenize';
import { PRIO, type Candidate } from './candidate';

interface PersonMatch {
  end: number;
  ids: string[];
}

function nameTokens(env: Env): { id: string; norms: string[] }[] {
  return env.ctx.people.map((p) => ({ id: p.id, norms: tokenize(p.name).map((t) => t.norm) }));
}

/** One name (possibly several tokens) at i, possessive 's allowed on its last token. */
function nameAt(env: Env, names: { id: string; norms: string[] }[], i: number): { end: number; id: string } | null {
  for (const p of names) {
    if (p.norms.length === 0) continue;
    const ok = p.norms.every((w, k) => {
      const have = env.tokens[i + k]?.norm ?? '';
      return have === w || (k === p.norms.length - 1 && (have === `${w}'s` || have === `${w}'`));
    });
    if (ok) return { end: i + p.norms.length, id: p.id };
  }
  return null;
}

function peopleAt(env: Env, names: { id: string; norms: string[] }[], i: number): PersonMatch | null {
  const tk = env.tokens;
  const w = tk[i]?.norm ?? '';
  if (GROUP_WORDS.has(w) && tk[i + 1]?.kind === 'number') {
    const g = fold(tk[i + 1]?.text ?? '');
    const ids = env.ctx.people.filter((p) => p.group !== null && fold(p.group) === g).map((p) => p.id);
    return ids.length > 0 ? { end: i + 2, ids } : null;
  }
  const det = DETERMINERS.has(w) ? 1 : 0;
  const head = tk[i + det]?.norm ?? '';
  if (KIDS_WORDS.has(head)) {
    const ids = env.ctx.people.filter((p) => p.role === 'kid').map((p) => p.id);
    return ids.length > 0 ? { end: i + det + 1, ids } : null;
  }
  if (EVERYONE_WORDS.has(head) && !CALENDAR_WORDS.has(tk[i + det + 1]?.norm ?? '')) {
    return { end: i + det + 1, ids: env.ctx.people.map((p) => p.id) };
  }
  const first = nameAt(env, names, i);
  if (!first) return null;
  const ids = [first.id];
  let end = first.end;
  while (AND_WORDS.has(tk[end]?.norm ?? '')) {
    const next = nameAt(env, names, end + 1);
    if (!next) break;
    if (!ids.includes(next.id)) ids.push(next.id);
    end = next.end;
  }
  return { end, ids };
}

export function matchPeople(env: Env): Candidate[] {
  const out: Candidate[] = [];
  const names = nameTokens(env);
  let i = 0;
  while (i < env.tokens.length) {
    const w = env.tokens[i]?.norm ?? '';
    const withWord = WITH_WORDS.has(w);
    const connector = withWord || FOR_WORDS.has(w);
    const m = (connector ? peopleAt(env, names, i + 1) : null) ?? null;
    if (m) {
      out.push({ kind: 'for', start: i + 1, end: m.end, lead: 1, prio: PRIO.for, data: { t: 'for', ids: m.ids, withAuthor: withWord } });
      i = m.end;
      continue;
    }
    const bare = peopleAt(env, names, i);
    if (bare) {
      out.push({ kind: 'for', start: i, end: bare.end, lead: 0, prio: PRIO.for, data: { t: 'for', ids: bare.ids, withAuthor: false } });
      i = bare.end;
      continue;
    }
    i++;
  }
  return out;
}
