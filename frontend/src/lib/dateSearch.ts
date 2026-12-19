/**
 * @file dateSearch.ts
 * @description The `?date=` search parameter of the family home page: a real `YYYY-MM-DD` is kept, anything else is dropped so the page shows today.
 * Used by: the `/home` route.
 */
const isDate = (value: unknown): value is string => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value);

export function dateSearch(search: Record<string, unknown>): { date?: string } {
  return isDate(search.date) ? { date: search.date } : {};
}
