/**
 * @file when.fuzz.test.ts
 * @description Seeded random-input property test (spans stay in bounds, non-empty, ordered, non-overlapping, and quote the
 * input; nothing throws) and the timing budget: a 120-character line parses in under 1 ms.
 * Used by: Vitest.
 */
import { describe, expect, it } from 'vitest';
import vectors from '@shared/when-vectors.json';
import { parseEntry, type WhenContext } from './index';

const ctx = vectors.context as unknown as WhenContext;

/** mulberry32: a small seeded generator so a failure can be replayed. */
function rng(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const PIECES = [
  'Football', 'Tim', 'Nina', 'Mila', 'every', 'wed', 'elke', 'woensdag', '16:45', '16.45', 'to', 'tot', 'at', 'bij', '@', 'VV Parkland',
  'Oma', "Oma's", 'and', 'en', 'with', 'met', 'for', 'voor', '2', 'hours', 'uur', 'lang', 'half', 'vijf', '4pm', '16u', 'next', 'volgende',
  'friday', 'tomorrow', 'morgen', '13', 'November', 'nov', '13/11', '13-11-2026', 'the', '20th', 'in', 'op', 'on', 'until', 'family',
  'calendar', 'agenda', 'my', 'mijn', 'group', 'groep', '5', 'term', 'time', 'school', 'weeks', 'only', 'all', 'day', 'tonight', 'om', 'de',
  'week', '🎂', 'é', '́', ',', '.', '-', "'", '99:99', '31', '0',
];
const CHARS = ['a', 'Z', '1', ' ', ' ', ':', '.', '/', '-', '@', "'", '’', '🎂', 'é', '́', ' ', '\ud800', '\n'];

function randomLine(rand: () => number): string {
  const n = 1 + Math.floor(rand() * 12);
  let s = '';
  for (let i = 0; i < n; i++) {
    const useChar = rand() < 0.2;
    const list = useChar ? CHARS : PIECES;
    s += list[Math.floor(rand() * list.length)] ?? '';
    if (rand() < 0.85) s += ' ';
  }
  return s;
}

describe('parseEntry properties', () => {
  it('keeps spans in bounds, ordered and non-overlapping on random input', () => {
    const rand = rng(20261109);
    for (let k = 0; k < 4000; k++) {
      const line = randomLine(rand);
      const got = parseEntry(line, ctx);
      let prevEnd = 0;
      for (const sp of got.spans) {
        expect(sp.start, line).toBeGreaterThanOrEqual(prevEnd);
        expect(sp.end, line).toBeGreaterThan(sp.start);
        expect(sp.end, line).toBeLessThanOrEqual(line.length);
        expect(sp.text, line).toBe(line.slice(sp.start, sp.end));
        prevEnd = sp.end;
      }
    }
  });
});

describe('parseEntry speed', () => {
  it('parses a 120-character line in under 1 ms', () => {
    const line = 'Football Tim every wed 16:45 to 18:15 at VV Parkland term time with Mila and Nina in my calendar until 18 December';
    expect(line.length).toBeLessThanOrEqual(120);
    for (let i = 0; i < 200; i++) parseEntry(line, ctx);
    const runs = 1000;
    const t0 = performance.now();
    for (let i = 0; i < runs; i++) parseEntry(line, ctx);
    const per = (performance.now() - t0) / runs;
    console.info(`parseEntry: ${per.toFixed(3)} ms per ${line.length}-character line`);
    expect(per).toBeLessThan(1);
  });
});
