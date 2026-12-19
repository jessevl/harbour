/**
 * @file calendars.ts
 * @description Explicit calendar phrases: "in my calendar", "family calendar", "in mijn agenda", "op de familieagenda".
 * The span covers the whole phrase with its preposition (rule 6). "Family" followed by "calendar" is the calendar, not
 * everyone; people.ts leaves that word alone.
 * Used by: index.ts.
 */
import type { Env } from '../env';
import {
  CALENDAR_DETERMINERS,
  CALENDAR_PREPOSITIONS,
  CALENDAR_WORDS,
  FAMILY_ADJECTIVES,
  FAMILY_CALENDAR_ONE,
  MY_WORDS,
  PERSONAL_ADJECTIVES,
} from '../lexicon';
import { PRIO, type Candidate } from './candidate';

function calendarAt(env: Env, i: number): Candidate | null {
  const tk = env.tokens;
  let j = i;
  if (CALENDAR_PREPOSITIONS.has(tk[j]?.norm ?? '')) j++;
  let my = false;
  if (CALENDAR_DETERMINERS.has(tk[j]?.norm ?? '')) {
    my = MY_WORDS.has(tk[j]?.norm ?? '');
    j++;
  }
  const w = tk[j]?.norm ?? '';
  const next = tk[j + 1]?.norm ?? '';
  let end = -1;
  let calendar: 'family' | 'personal' = 'family';
  if (FAMILY_CALENDAR_ONE.has(w)) end = j + 1;
  else if (FAMILY_ADJECTIVES.has(w) && CALENDAR_WORDS.has(next)) end = j + 2;
  else if (PERSONAL_ADJECTIVES.has(w) && CALENDAR_WORDS.has(next)) {
    end = j + 2;
    calendar = 'personal';
  } else if (my && CALENDAR_WORDS.has(w)) {
    end = j + 1;
    calendar = 'personal';
  }
  return end < 0 ? null : { kind: 'calendar', start: i, end, lead: 0, prio: PRIO.calendar, data: { t: 'calendar', calendar } };
}

export function matchCalendars(env: Env): Candidate[] {
  const out: Candidate[] = [];
  for (let i = 0; i < env.tokens.length; i++) {
    const c = calendarAt(env, i);
    if (c) out.push(c);
  }
  return out;
}
