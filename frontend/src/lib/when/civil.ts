/**
 * @file civil.ts
 * @description Calendar arithmetic on whole days since 1970-01-01 (proleptic Gregorian), so date maths needs no Date
 * object and no time zone: the parser works on local wall-clock days. Weekdays count from Monday = 0 because weeks start
 * on Monday (rule 16).
 * Used by: match/dates.ts, match/repeats.ts, derive.ts, env.ts.
 */

/** Days since 1970-01-01 of a civil date (Hinnant's algorithm). */
export function daysFromCivil(y: number, m: number, d: number): number {
  const yy = m <= 2 ? y - 1 : y;
  const era = Math.floor(yy / 400);
  const yoe = yy - era * 400;
  const doy = Math.floor((153 * (m + (m > 2 ? -3 : 9)) + 2) / 5) + d - 1;
  const doe = yoe * 365 + Math.floor(yoe / 4) - Math.floor(yoe / 100) + doy;
  return era * 146097 + doe - 719468;
}

export function civilFromDays(z0: number): { y: number; m: number; d: number } {
  const z = z0 + 719468;
  const era = Math.floor(z / 146097);
  const doe = z - era * 146097;
  const yoe = Math.floor((doe - Math.floor(doe / 1460) + Math.floor(doe / 36524) - Math.floor(doe / 146096)) / 365);
  const doy = doe - (365 * yoe + Math.floor(yoe / 4) - Math.floor(yoe / 100));
  const mp = Math.floor((5 * doy + 2) / 153);
  const d = doy - Math.floor((153 * mp + 2) / 5) + 1;
  const m = mp < 10 ? mp + 3 : mp - 9;
  return { y: yoe + era * 400 + (m <= 2 ? 1 : 0), m, d };
}

/** Monday = 0 ... Sunday = 6. */
export function weekdayOf(days: number): number {
  return (((days % 7) + 7) + 3) % 7;
}

export function daysInMonth(y: number, m: number): number {
  return daysFromCivil(m === 12 ? y + 1 : y, m === 12 ? 1 : m + 1, 1) - daysFromCivil(y, m, 1);
}

const p2 = (n: number): string => String(n).padStart(2, '0');

export function fmtDate(days: number): string {
  const { y, m, d } = civilFromDays(days);
  return `${String(y).padStart(4, '0')}-${p2(m)}-${p2(d)}`;
}

export function fmtDateTime(days: number, minutes: number): string {
  return `${fmtDate(days)}T${p2(Math.floor(minutes / 60))}:${p2(minutes % 60)}:00`;
}
