/**
 * @file markWords.ts
 * @description Splits a text into runs, the ones that match a search word marked, so a hit's subject and snippet can show why it matched. Matching is case-insensitive and ignores accents, and starts at the beginning of a word (a prefix, as the search itself matches: "day" marks Day and Days, not the end of Friday); a word of one letter is not marked (it would light up half the text). Quoted phrases count as one word.
 * Used by: SearchHits.
 */

export interface Run {
  text: string;
  marked: boolean;
}

/** The words of a search text worth marking: lower case, no quotes, no more than the first eight. */
export function searchWords(q: string): string[] {
  const out: string[] = [];
  for (const m of q.matchAll(/"([^"]+)"|(\S+)/g)) {
    const word = (m[1] ?? m[2] ?? '').trim().toLowerCase();
    if (word.length >= 2 && !out.includes(word)) out.push(word);
  }
  return out.slice(0, 8);
}

function fold(text: string): string {
  // NFD can change the length of a letter run; only strip marks letter by letter so indexes stay the same.
  return [...text].map((c) => (c.normalize('NFD')[0] ?? c).toLowerCase()).join('');
}

/** A letter or digit of any script: a match may not start right after one. */
const INSIDE = /[\p{L}\p{N}]/u;

export function markRuns(text: string, words: readonly string[]): Run[] {
  if (words.length === 0 || text === '') return [{ text, marked: false }];
  const chars = [...text];
  const flat = chars.map((c) => (c.normalize('NFD')[0] ?? c).toLowerCase());
  const lit = new Array<boolean>(chars.length).fill(false);
  for (const raw of words) {
    const word = [...fold(raw)];
    for (let i = 0; i + word.length <= flat.length; i++) {
      if (i > 0 && INSIDE.test(flat[i - 1] ?? '')) continue;
      if (word.every((c, k) => flat[i + k] === c)) for (let k = 0; k < word.length; k++) lit[i + k] = true;
    }
  }
  const runs: Run[] = [];
  chars.forEach((c, i) => {
    const marked = lit[i] === true;
    const last = runs[runs.length - 1];
    if (last && last.marked === marked) last.text += c;
    else runs.push({ text: c, marked });
  });
  return runs;
}

/** A snippet's text from a few words before its first match, with "…" in front, so the match is in the first line of a hit and not behind the line's ellipsis (a marked word cut off by `text-overflow` leaves its coloured box under the "…", which draws as a block). A text whose first match is near its start, or with none, is returned as it is. */
export function aroundFirstMatch(text: string, words: readonly string[], lead = 28): string {
  const runs = markRuns(text, words);
  let at = 0;
  for (const run of runs) {
    if (run.marked) break;
    at += [...run.text].length;
  }
  const chars = [...text];
  if (at <= lead || at >= chars.length) return text;
  let from = at - lead;
  while (from > 0 && chars[from - 1] !== ' ') from -= 1; // start at a word
  return `… ${chars.slice(from).join('')}`;
}
