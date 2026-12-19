/**
 * @file mode.ts
 * @description The explicit dev switch that lets the app run on in-memory fixtures instead of the real API (calendar, contacts, devices and visibility): `VITE_CALENDAR_FIXTURES=1` at build or start, or, in development only, `localStorage['harbour-calendar-fixtures'] = '1'`. Off by default; the e2e specs run against the real seeded backend and do not set it. The fixtures are the seed's week and an in-memory server; sign-in and the household always come from the real server.
 * Used by: the calendar, contacts, devices and visibility APIs, the calendar store and the clock.
 */
const KEY = 'harbour-calendar-fixtures';

export function fixtureMode(): boolean {
  if (import.meta.env.VITE_CALENDAR_FIXTURES === '1') return true;
  if (!import.meta.env.DEV) return false;
  try {
    return localStorage.getItem(KEY) === '1';
  } catch {
    return false;
  }
}
