/**
 * @file calendarSearch.ts
 * @description The search parameters of `/calendar`: `?date=2026-11-10&event=<object>` opens the calendar at that day with the event selected and its panel open, which is how a mail links to the event made from it; `?view=` names the view, and the calendar keeps `date` and `view` in the address as it moves, so a reload or the back button returns to the same week. A malformed value is dropped, so the calendar opens as it would without it.
 * Used by: the `/calendar` route, useCalendarSearch, the thread's event lines and the found card's Open.
 */
export type CalendarSearchView = 'day' | 'week' | 'month' | 'lanes' | 'agenda' | 'year' | 'three';
const VIEWS: readonly string[] = ['day', 'week', 'month', 'lanes', 'agenda', 'year', 'three'];

export interface CalendarSearch {
  date?: string;
  event?: string;
  view?: CalendarSearchView;
}

export function calendarSearch(search: Record<string, unknown>): CalendarSearch {
  const out: CalendarSearch = {};
  if (typeof search.date === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(search.date)) out.date = search.date;
  // The router reads a value that looks like JSON as JSON: an id of only digits arrives as a number.
  const event = typeof search.event === 'number' && Number.isSafeInteger(search.event) ? String(search.event) : search.event;
  if (typeof event === 'string' && /^[\w-]{1,64}$/.test(event)) out.event = event;
  if (typeof search.view === 'string' && VIEWS.includes(search.view)) out.view = search.view as CalendarSearchView;
  return out;
}

/** The link that opens one event: `/calendar?date=2026-11-10&event=<object>`, its day being the date of its RFC 3339 start (in the household's zone). */
export function eventHref(event: { object: string; start: string }): string {
  return `/calendar?date=${event.start.slice(0, 10)}&event=${encodeURIComponent(event.object)}`;
}
