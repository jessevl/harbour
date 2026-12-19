/**
 * @file holidays.test.ts
 * @description The public holidays of a day and their words.
 */
import { describe, expect, it } from 'vitest';
import type { Holiday } from '@/api/davTypes';
import { holidaysOn, holidayWords } from './holidays';

const day = (date: string, name: string, note = ''): Holiday => ({ date, name, note, country: 'NL' });

describe('public holidays', () => {
  it('lists the holidays of one day', () => {
    const all = [day('2026-12-25', 'Eerste Kerstdag'), day('2026-12-26', 'Tweede Kerstdag')];
    expect(holidaysOn('2026-12-26', all).map((h) => h.name)).toEqual(['Tweede Kerstdag']);
    expect(holidaysOn('2026-12-27', all)).toEqual([]);
  });

  it('says the note after the name, and the name alone without one', () => {
    expect(holidayWords(day('2026-04-03', 'Goede Vrijdag', 'Not a day off for everyone.'))).toBe('Goede Vrijdag · Not a day off for everyone.');
    expect(holidayWords(day('2026-04-27', 'Koningsdag'))).toBe('Koningsdag');
  });
});
