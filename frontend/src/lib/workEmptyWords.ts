/**
 * @file workEmptyWords.ts
 * @description What the Work view's empty line says: the work calendar there is (or that none is connected), and what Work shows.
 * Used by: the Work line of the calendar page.
 */
import type { CalCollection } from '@/api/davTypes';

/** The words: which work calendars there are, and what Work is. */
export function workEmptyWords(collections: readonly Pick<CalCollection, 'work' | 'name' | 'kind'>[], period: string): { text: string; connect: boolean } {
  const names = collections.filter((c) => c.work && c.kind === 'calendar').map((c) => c.name);
  const shows = 'Work shows your work calendars and your own meetings and calls, without the family’s things.';
  if (names.length === 0) return { text: `No work calendar is connected. ${shows}`, connect: true };
  return { text: `Nothing from ${names.length === 1 ? names[0] : 'your work calendars'} ${period}. ${shows}`, connect: false };
}
