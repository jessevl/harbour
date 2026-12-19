/**
 * @file index.ts
 * @description Typed entry: `parseEntry(text, ctx)` reads a line such as "Football Tim every wed 16:45 to 18:15 at
 * VV Parkland", in English, Dutch or both, and returns the title, who it is for, start and end, repeat, place, calendar,
 * and the chip spans (UTF-16 offsets). The Go twin in backend/internal/extract/when must give
 * the same answers; both run shared/when-vectors.json.
 *
 * Rules the vectors fixed:
 * 1. Time qualifiers (at, om, from, vanaf, van, around, rond, omstreeks, by, uiterlijk) and durations are inside time
 *    spans. Place, for, with and met connectors are outside their spans and leave the title; "on"/"op" before a date too.
 *    "in 3 days" and "over 3 dagen" keep the preposition inside the date span.
 * 2. "at"/"om" before a number starts a time, not a place. 3. "all day" and "hele dag" are a time span.
 * 4. "tonight"/"vanavond" is a date span that also sets 19:00 with hint around.
 * 5. An explicit "today" with a past time keeps today and warns past-time; only a time with no date rolls to tomorrow.
 * 6. Calendar spans cover the phrase with its preposition; "family calendar" is the calendar, not everyone.
 * 7. "Family" as a word means everyone, even first. 8. "with" before a non-person stays in the title.
 * 9. "and"/"en" between weekdays joins weekdays. 10. A weekday after "om de week" joins the repeat span.
 * 11. "tot" before a date is an until, even right after a time. 12. Ordinal days take "the"; monthly + ordinal day writes
 *     BYMONTHDAY, yearly writes FREQ=YEARLY only. 13. The title can be empty. 14. "op" before an unknown place stays in
 *     the title. 15. The title is capitalised only when its first character is a letter. 16. Weeks start on Monday.
 * 17. "Oma" alone is neither person nor place; the longest alias wins.
 * 18. "thuis" without a connector is not a place. 19. An e-mail address, with its with/met/and/en, and "with <contact>" are guests,
 *     not title or place (guests.ts). 20. A day and month with no year that passed in the last 45 days stays this year.
 * Priority at equal length: calendar phrase, place, repeat, date, time, person.
 * Used by: the calendar chip entry (src/ui/ChipEntry.tsx).
 */
import { derive } from './derive';
import { findGuests } from './guests';
import { makeEnv, type Env } from './env';
import { matchCalendars } from './match/calendars';
import type { Candidate } from './match/candidate';
import { matchDates } from './match/dates';
import { matchPeople } from './match/people';
import { matchPlaces } from './match/places';
import { matchRepeats } from './match/repeats';
import { matchTimes } from './match/times';
import { matchZones } from './match/zones';
import { selectCandidates } from './select';
import { DATE_CONNECTORS } from './lexicon';
import { tokenize } from './tokenize';
import type { Span, WhenContext, WhenParse } from './types';

export type { WhenContext, WhenGuest, WhenParse } from './types';

function buildTitle(env: Env, sel: Candidate[]): string {
  const gone: boolean[] = new Array<boolean>(env.tokens.length).fill(false);
  for (const c of sel) {
    for (let k = c.start - c.lead; k < c.end; k++) gone[k] = true;
    const before = c.start - 1;
    if (c.data.t === 'date' && before >= 0 && !gone[before] && DATE_CONNECTORS.has(env.tokens[before]?.norm ?? '')) gone[before] = true;
  }
  let out = '';
  let cursor = 0;
  env.tokens.forEach((t, i) => {
    if (!gone[i]) return;
    out += env.text.slice(cursor, t.start);
    cursor = t.end;
  });
  out += env.text.slice(cursor);
  const title = out.replace(/\s+/g, ' ').trim();
  const first = [...title][0];
  if (first !== undefined && /^\p{L}$/u.test(first)) {
    const up = first.toUpperCase();
    if (up.length === first.length) return up + title.slice(first.length);
  }
  return title;
}

export function parseEntry(text: string, ctx: WhenContext): WhenParse {
  // Guests first: their words are blanked, so the matchers and the title never see them.
  const found = findGuests(text, ctx);
  const tokens = tokenize(found.masked);
  const env = makeEnv(found.masked, tokens, ctx);
  const all = [
    ...matchCalendars(env),
    ...matchPeople(env),
    ...matchPlaces(env),
    ...matchRepeats(env),
    ...matchDates(env),
    ...matchTimes(env),
    ...matchZones(env),
  ];
  const sel = selectCandidates(env, all);
  const spans: Span[] = sel.map((c) => {
    const start = tokens[c.start]?.start ?? 0;
    const end = tokens[c.end - 1]?.end ?? start;
    return { kind: c.kind, start, end, text: text.slice(start, end) };
  });
  return { title: buildTitle(env, sel), ...derive(env, sel), guests: found.guests, spans: [...spans, ...found.spans].sort((a, b) => a.start - b.start) };
}
