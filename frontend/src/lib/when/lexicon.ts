/**
 * @file lexicon.ts
 * @description English and Dutch word tables, all in folded form (lower case, no diacritics). Two-letter Dutch weekday
 * forms (ma, di, wo, do, vr, za, zo) are left out on purpose: they are ordinary words too often. The Go twin
 * (lexicon.go) carries the same tables.
 * Used by: every matcher in match/.
 */

function table(entries: Record<string, string>): ReadonlyMap<string, number> {
  const m = new Map<string, number>();
  for (const [words, v] of Object.entries(entries)) for (const w of words.split(' ')) m.set(w, Number(v));
  return m;
}

/** Monday = 0. */
export const WEEKDAYS = table({
  'monday mon maandag': '0',
  'tuesday tue tues dinsdag': '1',
  'wednesday wed woensdag woe': '2',
  'thursday thu thur thurs donderdag': '3',
  'friday fri vrijdag': '4',
  'saturday sat zaterdag': '5',
  'sunday sun zondag': '6',
});

export const MONTHS = table({
  'january jan januari': '1',
  'february feb februari': '2',
  'march mar maart mrt': '3',
  'april apr': '4',
  'may mei': '5',
  'june jun juni': '6',
  'july jul juli': '7',
  'august aug augustus': '8',
  'september sep sept': '9',
  'october oct oktober okt': '10',
  'november nov': '11',
  'december dec': '12',
});

/** Number words, for "half vijf" and "om de twee weken". */
export const NUMBER_WORDS = table({
  'one een': '1',
  'two twee': '2',
  'three drie': '3',
  'four vier': '4',
  'five vijf': '5',
  'six zes': '6',
  'seven zeven': '7',
  'eight acht': '8',
  'nine negen': '9',
  'ten tien': '10',
  'eleven elf': '11',
  'twelve twaalf': '12',
});

/** Time qualifiers: the hint they set and whether a bare number may follow ("at 5"). */
export const TIME_QUALIFIERS: ReadonlyMap<string, { hint: '' | 'around' | 'by'; bare: boolean }> = new Map([
  ['at', { hint: '', bare: true }],
  ['om', { hint: '', bare: true }],
  ['from', { hint: '', bare: false }],
  ['vanaf', { hint: '', bare: false }],
  ['van', { hint: '', bare: false }],
  ['around', { hint: 'around', bare: false }],
  ['rond', { hint: 'around', bare: false }],
  ['omstreeks', { hint: 'around', bare: false }],
  ['by', { hint: 'by', bare: false }],
  ['uiterlijk', { hint: 'by', bare: false }],
]);

export const RANGE_SEPARATORS: ReadonlySet<string> = new Set(['to', 'tot']);
export const UNTIL_WORDS: ReadonlySet<string> = new Set(['until', 'tot']);
export const EVERY_WORDS: ReadonlySet<string> = new Set(['every', 'each', 'elke', 'iedere', 'ieder']);
export const AND_WORDS: ReadonlySet<string> = new Set(['and', 'en', '&', ',']);
export const DATE_CONNECTORS: ReadonlySet<string> = new Set(['on', 'op']);

/** Minutes per unit word, for durations. */
export const DURATION_UNITS = table({
  'hour hours hr hrs h uur uren': '60',
  'min mins minute minutes minuut minuten': '1',
});

/** Position words of a monthly weekday: 1..4, last = -1. */
export const ORDINAL_WORDS = table({
  'first eerste': '1',
  'second tweede': '2',
  'third derde': '3',
  'fourth vierde': '4',
  'last laatste': '-1',
});

export const WEEK_WORDS: ReadonlySet<string> = new Set(['week', 'weeks', 'weken']);
export const DAY_WORDS: ReadonlySet<string> = new Set(['day', 'days', 'dag', 'dagen']);

export type Freq = 'DAILY' | 'WEEKLY' | 'MONTHLY' | 'YEARLY';
export interface RepeatWord {
  freq: Freq;
  weekdays?: boolean;
}

/** One-word repeats. */
export const REPEAT_WORDS: ReadonlyMap<string, RepeatWord> = new Map<string, RepeatWord>([
  ['daily', { freq: 'DAILY' }],
  ['dagelijks', { freq: 'DAILY' }],
  ['weekly', { freq: 'WEEKLY' }],
  ['wekelijks', { freq: 'WEEKLY' }],
  ['monthly', { freq: 'MONTHLY' }],
  ['maandelijks', { freq: 'MONTHLY' }],
  ['yearly', { freq: 'YEARLY' }],
  ['annually', { freq: 'YEARLY' }],
  ['jaarlijks', { freq: 'YEARLY' }],
  ['weekdays', { freq: 'WEEKLY', weekdays: true }],
  ['doordeweeks', { freq: 'WEEKLY', weekdays: true }],
]);

/** Words after "every" that name a unit. */
export const UNIT_AFTER_EVERY: ReadonlyMap<string, RepeatWord> = new Map<string, RepeatWord>([
  ['day', { freq: 'DAILY' }],
  ['dag', { freq: 'DAILY' }],
  ['week', { freq: 'WEEKLY' }],
  ['month', { freq: 'MONTHLY' }],
  ['maand', { freq: 'MONTHLY' }],
  ['year', { freq: 'YEARLY' }],
  ['jaar', { freq: 'YEARLY' }],
  ['weekday', { freq: 'WEEKLY', weekdays: true }],
  ['weekdays', { freq: 'WEEKLY', weekdays: true }],
]);

/** "Term time only" phrases. */
export const TERM_PHRASES: readonly (readonly string[])[] = [
  ['not', 'in', 'the', 'holidays'],
  ['niet', 'in', 'de', 'vakanties'],
  ['niet', 'in', 'de', 'vakantie'],
  ['only', 'in', 'term', 'time'],
  ['school', 'weeks', 'only'],
  ['alleen', 'schoolweken'],
  ['term', 'time'],
  ['school', 'weeks'],
  ['schoolweken'],
];

export const PLACE_FREE_CONNECTORS: ReadonlySet<string> = new Set(['at', 'bij', '@']);
export const PLACE_KNOWN_CONNECTORS: ReadonlySet<string> = new Set(['in', 'op']);
export const WITH_WORDS: ReadonlySet<string> = new Set(['with', 'met']);
export const FOR_WORDS: ReadonlySet<string> = new Set(['for', 'voor']);
export const GROUP_WORDS: ReadonlySet<string> = new Set(['group', 'groep']);
export const EVERYONE_WORDS: ReadonlySet<string> = new Set(['everyone', 'iedereen', 'family', 'familie', 'gezin']);
export const KIDS_WORDS: ReadonlySet<string> = new Set(['kids', 'kinderen']);
export const DETERMINERS: ReadonlySet<string> = new Set(['the', 'de', 'het']);

export const CALENDAR_WORDS: ReadonlySet<string> = new Set(['calendar', 'agenda', 'kalender']);
export const FAMILY_CALENDAR_ONE: ReadonlySet<string> = new Set(['familieagenda', 'familiekalender', 'gezinsagenda', 'gezinskalender']);
export const FAMILY_ADJECTIVES: ReadonlySet<string> = new Set(['family', 'familie', 'gezins']);
export const PERSONAL_ADJECTIVES: ReadonlySet<string> = new Set(['personal', 'persoonlijke', 'private']);
export const CALENDAR_PREPOSITIONS: ReadonlySet<string> = new Set(['in', 'op', 'on', 'to']);
export const CALENDAR_DETERMINERS: ReadonlySet<string> = new Set(['my', 'mijn', 'the', 'de', 'het', 'our', 'onze']);
export const MY_WORDS: ReadonlySet<string> = new Set(['my', 'mijn']);
