/**
 * @file normalize.ts
 * @description Case and diacritic folding for matching: lower case, NFD with combining marks removed, typographic
 * apostrophes made plain. Matching works on one token at a time, so no index map back to the input is needed: a token
 * keeps its own UTF-16 start and end.
 * Used by: tokenize.ts.
 */

const MARKS = /\p{M}/gu;

export function fold(s: string): string {
  return s.toLowerCase().normalize('NFD').replace(MARKS, '').replace(/[’‘ʼ]/g, "'");
}
