/**
 * @file warm.ts
 * @description What a route's loader starts when a rail button, tab or link is hovered or focused, or the route opens: the screen's first request, begun and not awaited, so the answer is in the cache when the page renders. Each function is idempotent and swallows its errors; a warm-up that fails costs nothing. This file is loaded with a dynamic import from the route files, so none of it joins the entry chunk.
 * Also `warmDevice`: at sign-in and once a day it fills the device for the phone flows (see its comment).
 * Used by: useSyncEngine (warmDevice) and the loaders of routes/calendar.tsx, contacts*.tsx and settings*.tsx.
 */
import { keptTimeZone, selectFirstDay, useHouseholdStore } from '@/stores/householdStore';
import { useCalendarStore, windowFor } from '@/stores/calendarStore';
import { addDays, nowIn, weekStart } from '@/lib/calendarDates';
import type { FirstDay } from '@/lib/firstDay';
import { loadWindow, prefetchWindow, type WindowSpec } from './dav/windows';

/** Fetches the window the calendar will open on into the window cache. */
export function warmCalendar(): void {
  const tz = useHouseholdStore.getState().household?.timeZone;
  if (!tz) return;
  const { view, anchor } = useCalendarStore.getState();
  void prefetchWindow(windowFor(view, anchor || nowIn(tz).date, tz, selectFirstDay(useHouseholdStore.getState())));
}

/**
 * Starts the first screen's week at once, from what the device knows, without waiting for the household or even for the device's database: the zone and the first day of the week are the household's as this device last saw them (short strings in localStorage), else the device's own zone and Monday, which is the household's in nearly every home; the window is the view the calendar store kept (or this week). The screen's own ask shares this request when the zones agree; when they do not it asks again, and this one only filled the cache.
 */
export function warmFirstScreen(): void {
  const path = window.location.pathname;
  if (path !== '/' && !path.startsWith('/calendar')) return;
  if (useHouseholdStore.getState().household) return;
  const tz = keptTimeZone() ?? Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (!tz) return;
  const { view, anchor } = useCalendarStore.getState();
  void prefetchWindow(windowFor(view, anchor || nowIn(tz).date, tz, selectFirstDay(useHouseholdStore.getState())));
}

/** Loads the contacts store's chunk and the device's cards behind it. */
export function warmContacts(): void {
  void import('@/stores/contactsStore');
}

/** Loads the Settings page chunk. */
export function warmSettings(): void {
  void import('@/features/settings/SettingsPage');
}

/** How many weeks ahead of this one the device holds before it goes offline. */
export const WARM_WEEKS_AHEAD = 4;
const WARMED_KEY = 'warmedOn';

/** The windows warmDevice fetches: this week to four weeks ahead, one per week from the household's first day (`first`), and the month view around today. Pure, for the test. */
export function warmWindows(today: string, tz: string, first: FirstDay): WindowSpec[] {
  const start = weekStart(today, first);
  const weeks = Array.from({ length: WARM_WEEKS_AHEAD + 1 }, (_, i) => windowFor('week', addDays(start, 7 * i), tz, first));
  return [...weeks, windowFor('month', today, tz, first)];
}

/**
 * Fills the device for the phone flows: the calendar windows of warmWindows, and today's care day (adults), so Calendar and People, with the day's care and dinner, open offline on what was there. Runs at sign-in and once a day (the day is kept in `meta`); a failure costs nothing and leaves the day unmarked, so the next start tries again.
 * @returns whether anything was fetched.
 */
export async function warmDevice(): Promise<boolean> {
  const household = useHouseholdStore.getState().household;
  if (!household) return false;
  const tz = household.timeZone;
  const today = nowIn(tz).date;
  const { getMeta, setMeta } = await import('./offlineDb');
  if ((await getMeta<string>(WARMED_KEY)) === today) return false;
  const specs = warmWindows(today, tz, selectFirstDay(useHouseholdStore.getState()));
  const me = (await import('@/stores/authStore')).useAuthStore.getState().me?.id;
  const role = household.people.find((p) => p.id === me)?.role;
  const kept = await import('@/stores/careAnswers');
  const care = import('@/api/careApi');
  // One request at a time, and only at idle (the caller): the warm-up must not queue behind or in front of the screen's own requests on a phone link.
  const steps: (() => Promise<unknown>)[] = specs.map((spec) => () => loadWindow(spec));
  if (role === 'adult') steps.push(async () => kept.keepCare(kept.dayKey(today), await (await care).getDay(today)));
  let complete = true;
  for (const step of steps) {
    try {
      await step();
    } catch {
      complete = false;
    }
  }
  if (complete) await setMeta(WARMED_KEY, today);
  return true;
}
