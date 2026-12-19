/**
 * @file firstDay.ts
 * @description The household's first day of the week as the date code counts it: 1 for Monday, 0 for Sunday (the numbers of `Date.getDay` and of Frameer's CalendarGrid), read from the API's name ("monday", "sunday"). A module of its own with no imports, so the household store, which is in the entry chunk, can read it without bringing the calendar's date library.
 * Used by: lib/calendarDates and the household store.
 */

/** The first day of the week: 1 for Monday, 0 for Sunday. */
export type FirstDay = 0 | 1;

/** The household's first day of the week from its API name: Sunday for "sunday", else Monday. */
export function firstDayOf(name: string | undefined): FirstDay {
  return name === 'sunday' ? 0 : 1;
}
