/**
 * @file yearView.ts
 * @description What the Year view needs, as pure functions: the windows that cover a year (the server answers at most 62 days at a time, so a year is seven asks), how many events each day has (a multi-day event counts on every day it covers; care drop-offs and pick-ups and computed calendars do not count, as in the status line, and the People toggles apply), and how busy that is on a five-step scale (0 free to 4 packed) that the view draws as shade and as dots, never colour alone.
 * Used by: the Year view and its data hook.
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import { addDays, daysBetween } from '@/lib/calendarDates';
import { daysOf, visibleInstances, type Toggles } from '@/lib/calendarFilter';
import type { WindowSpec } from '@/sync/dav/windows';

/** The longest window the server answers. */
export const MAX_WINDOW_DAYS = 62;

/** The windows that together cover January to December of `year`, each of at most 62 days. */
export function yearWindows(year: number, tz: string): WindowSpec[] {
  const start = `${year}-01-01`;
  const end = `${year + 1}-01-01`;
  const out: WindowSpec[] = [];
  for (let from = start; from < end; from = addDays(from, MAX_WINDOW_DAYS)) {
    const to = addDays(from, MAX_WINDOW_DAYS);
    out.push({ from, to: to < end ? to : end, tz });
  }
  return out;
}

/** Events per day (only days with at least one are listed). */
export function dayCounts(instances: readonly Instance[], collections: readonly CalCollection[], toggles: Toggles): Map<string, number> {
  const counts = new Map<string, number>();
  for (const instance of visibleInstances(instances, collections, toggles)) {
    if (instance.handoff) continue;
    const { first, last } = daysOf(instance);
    // A runaway span (a bad feed) must not fill the map.
    const length = Math.min(daysBetween(first, last), 60);
    for (let n = 0; n <= length; n += 1) {
      const day = addDays(first, n);
      counts.set(day, (counts.get(day) ?? 0) + 1);
    }
  }
  return counts;
}

export type BusyLevel = 0 | 1 | 2 | 3 | 4;

/** How busy a day with `count` events is: free, 1, 2 to 3, 4 to 5, 6 or more. */
export function busyLevel(count: number): BusyLevel {
  if (count <= 0) return 0;
  if (count === 1) return 1;
  if (count <= 3) return 2;
  if (count <= 5) return 3;
  return 4;
}

/** The months of a year as first days. */
export function yearMonths(year: number): string[] {
  return Array.from({ length: 12 }, (_, m) => `${year}-${String(m + 1).padStart(2, '0')}-01`);
}

/** The day a key moves to from `day` in a grid of days (a week is seven), or null for a key that does not move. */
export function moveDay(day: string, key: string): string | null {
  switch (key) {
    case 'ArrowLeft':
      return addDays(day, -1);
    case 'ArrowRight':
      return addDays(day, 1);
    case 'ArrowUp':
      return addDays(day, -7);
    case 'ArrowDown':
      return addDays(day, 7);
    default:
      return null;
  }
}
