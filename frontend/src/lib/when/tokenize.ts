/**
 * @file tokenize.ts
 * @description Splits an entry line into tokens with UTF-16 offsets. The regex is mirrored in the Go twin (tokenize.go),
 * so both sides cut the same pieces. Order of the alternatives matters: dd/mm dates, then clock forms, ordinals, numbers,
 * words (with 's possessives and inner hyphens), and any other single character.
 * Used by: index.ts, match/people.ts and match/places.ts (name and alias tokens).
 */
import { fold } from './normalize';

export type TokenKind = 'word' | 'number' | 'time' | 'datenum' | 'ordinal' | 'punct';

export interface Token {
  text: string;
  norm: string;
  start: number;
  end: number;
  kind: TokenKind;
}

/** One capture group per alternative, in the order of KINDS. */
const KINDS: readonly TokenKind[] = ['datenum', 'time', 'time', 'time', 'ordinal', 'number', 'word', 'punct'];
const PATTERN =
  /(\d{1,2}[/-]\d{1,2}(?:[/-]\d{4})?)|(\d{1,2}(?:[:.]\d{2})?[aApP][mM])|(\d{1,2}[:.]\d{2})|(\d{1,2}[uU])|(\d{1,2}(?:[sS][tT]|[nN][dD]|[rR][dD]|[tT][hH]))|(\d+)|(\p{L}[\p{L}\p{M}]*(?:['’]\p{L}+)*(?:-\p{L}[\p{L}\p{M}]*)*)|([^\s\p{Z}])/gu;

export function tokenize(text: string): Token[] {
  const re = new RegExp(PATTERN.source, 'gu');
  const out: Token[] = [];
  for (let m = re.exec(text); m; m = re.exec(text)) {
    let group = 1;
    while (m[group] === undefined) group++;
    out.push({ text: m[0], norm: fold(m[0]), start: m.index, end: m.index + m[0].length, kind: KINDS[group - 1] ?? 'punct' });
  }
  return out;
}
