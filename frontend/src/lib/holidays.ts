/**
 * @file holidays.ts
 * @description The public holidays of a day and how they read: the name, and with its note where there is room ("Goede Vrijdag · Not a day off for everyone."). Pure, so every view and the tests agree.
 * Used by: the calendar's week grid, month, Agenda and the phone's day list.
 */
import type { Holiday } from '@/api/davTypes';

/** The public holidays on one day. */
export function holidaysOn(day: string, holidays: readonly Holiday[]): Holiday[] {
  return holidays.filter((h) => h.date === day);
}

/** The name, then the note when there is one. */
export function holidayWords(holiday: Pick<Holiday, 'name' | 'note'>): string {
  return holiday.note ? `${holiday.name} · ${holiday.note}` : holiday.name;
}
