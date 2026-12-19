/**
 * @file when.vectors.test.ts
 * @description Runs every case of shared/when-vectors.json (the same file the Go twin runs) through parseEntry.
 * Used by: Vitest.
 */
import { describe, expect, it } from 'vitest';
import vectors from '@shared/when-vectors.json';
import { parseEntry, type WhenContext, type WhenParse } from './index';

interface Case {
  name: string;
  lang: string;
  input: string;
  now?: string;
  author?: string;
  view?: string;
  expect: Omit<WhenParse, 'warnings' | 'guests'> & { warnings?: string[]; guests?: WhenParse['guests'] };
}

const base = vectors.context as unknown as WhenContext;
const cases = vectors.cases as unknown as Case[];

describe('shared/when-vectors.json', () => {
  it('has the expected number of cases', () => {
    expect(cases.length).toBe(153);
  });

  it.each(cases.map((c) => [`${c.lang}: ${c.name}`, c] as const))('%s', (_name, c) => {
    const ctx: WhenContext = { ...base, now: c.now ?? base.now, author: c.author ?? base.author, ...(c.view ? { viewStart: c.view } : {}) };
    const got = parseEntry(c.input, ctx);
    expect({ ...got, warnings: got.warnings }).toEqual({ ...c.expect, guests: c.expect.guests ?? [], warnings: c.expect.warnings ?? [] });
  });
});
