/**
 * @file isoWeek.ts
 * @description The ISO 8601 week number of a plain date string: weeks start on Monday and week 1 is the one that holds the year's first Thursday, so 29 December can be week 1 of the next year and 1 January can be week 52 or 53 of the last. Pure arithmetic on UTC midnights, so a time zone or a clock change never moves a date. Dutch schools and clubs name weeks ("week 47"), which is why the calendar shows them.
 * A week that starts on Sunday (the household's setting) holds Sunday of one ISO week and Monday to Saturday of the next; it is numbered by the ISO week of most of its days, the one its Monday is in (`rowWeek`), so "week 47" names the same school week whichever day the grid starts on.
 * Used by: the week grid's header, the month view's rows and the mini month's caption.
 */
const DAY_MS = 86_400_000;

/** The ISO week (1 to 53) of `date` ("2026-11-09" gives 46). */
export function isoWeek(date: string): number {
  const [y = 1970, m = 1, d = 1] = date.slice(0, 10).split('-').map(Number);
  const at = Date.UTC(y, m - 1, d);
  const monday0 = (new Date(at).getUTCDay() + 6) % 7;
  // The Thursday of this date's week decides which year the week belongs to.
  const thursday = at + (3 - monday0) * DAY_MS;
  const year = new Date(thursday).getUTCFullYear();
  return Math.floor((thursday - Date.UTC(year, 0, 1)) / DAY_MS / 7) + 1;
}

/** The ISO week of a row of seven days from `first`: the week of its middle day, which holds most of its days (its Monday's week for a row from Sunday). */
export function rowWeek(first: string): number {
  const [y = 1970, m = 1, d = 1] = first.slice(0, 10).split('-').map(Number);
  return isoWeek(new Date(Date.UTC(y, m - 1, d) + 3 * DAY_MS).toISOString().slice(0, 10));
}
