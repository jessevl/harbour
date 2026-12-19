/**
 * @file movedRedirect.ts
 * @description Where a short address leads, pure so it is a table in a test: the plan (`/care`, `/care/plan`) is Settings › Care plan, and a day of care or of dinner (`/care?day=`, `/care/today?date=`, `/meals?day=` or `?week=`) is that day on the calendar, where the handoffs and the dinners are. The Family section that was (`/family/...`) leads the same way. Old links, bookmarks and notifications keep working.
 * Used by: the `/care/$`, `/meals` and `/family/$` redirect routes.
 */
export const CARE_PLAN_HREF = '/settings/care-plan';

/** The search of a moved address that still means something: the day it was showing. */
export interface MovedSearch {
  date?: string;
  day?: string;
  week?: string;
}

const isDate = (value: unknown): value is string => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value);

/** Keeps only real `YYYY-MM-DD` values of `date`, `day` and `week`. */
export function movedSearch(search: Record<string, unknown>): MovedSearch {
  const out: MovedSearch = {};
  if (isDate(search.date)) out.date = search.date;
  if (isDate(search.day)) out.day = search.day;
  if (isDate(search.week)) out.week = search.week;
  return out;
}

function calendarAt(search: MovedSearch): string {
  const day = search.day ?? search.date ?? search.week;
  return day ? `/calendar?date=${day}` : '/calendar';
}

/** `path` is the old address without its leading slash (`care/today`, `meals`, `family/care/plan`). */
export function movedRedirect(path: string, search: MovedSearch = {}): string {
  const parts = path.replace(/^\/+|\/+$/g, '').split('/');
  // `/family/care/...` is `/care/...` with one more step in front.
  const rest = parts[0] === 'family' ? parts.slice(1) : parts;
  const [first = '', second = ''] = rest;
  if (first === 'care' && (second === '' || second === 'plan') && !search.day) return CARE_PLAN_HREF;
  return calendarAt(search);
}
