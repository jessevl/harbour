/**
 * @file useCalendarSearch.ts
 * @description `/calendar?date=2026-11-10&event=<object>&view=week`: the calendar moves to that day and view, and once that window is loaded the event is selected and the side panel opened; `event` is then dropped from the address, so going back or changing the week does not reopen it. `date` and `view` stay and follow the calendar as it moves (a new history entry for each week or view), so a reload or the back button returns to the same week. An event the person cannot see, or that is gone, leaves the calendar at the day with nothing selected.
 * Used by: CalendarPage (after the store has started, so the move is not overwritten by the start).
 */
import { useEffect } from 'react';
import { getRouteApi, useRouter } from '@tanstack/react-router';
import type { Instance } from '@/api/davTypes';
import { dayOf } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { useNavigationStore } from '@/stores/navigationStore';

const calendarRoute = getRouteApi('/calendar');

/** The instance of an object to select: the one on the day asked for, else its first in the window. */
export function eventKeyOn(instances: readonly Instance[], object: string, date: string | undefined): string | null {
  const own = instances.filter((i) => i.object === object);
  return (own.find((i) => date !== undefined && dayOf(i.start) === date) ?? own[0])?.key ?? null;
}

/** Whether a window answer covers a day (`to` is exclusive). */
function covers(answer: { from: string; to: string }, date: string): boolean {
  return answer.from <= date && date < answer.to;
}

export function useCalendarSearch(started: boolean): void {
  const { date, event, view } = calendarRoute.useSearch();
  const navigate = calendarRoute.useNavigate();
  const router = useRouter();
  const answer = useCalendarStore((s) => s.answer);
  const anchor = useCalendarStore((s) => s.anchor);
  const settled = useCalendarStore((s) => s.settled);

  // The address names the day and the view: a link, a reload and the back button put the calendar there. Declared before the write below, so a link's own values are in the store when that looks.
  useEffect(() => {
    if (!started) return;
    const now = useCalendarStore.getState();
    if (view && now.view !== view) now.setView(view);
    if (date && now.anchor !== date) now.goTo(date);
  }, [started, date, view]);

  // And the other way: moving the calendar writes the address (a push, except the first time, which only completes it).
  const here = useCalendarStore((s) => s.view);
  useEffect(() => {
    if (!started) return;
    const now = useCalendarStore.getState();
    // Not when the page is being left (a sign-in that goes on to onboarding): the address would pull it back.
    if (router.state.location.pathname !== '/calendar' && router.state.location.pathname !== '/calendar/') return;
    if (now.anchor === '' || (now.anchor === date && now.view === view)) return;
    void navigate({ search: (prev) => ({ ...prev, date: now.anchor, view: now.view }), replace: date === undefined || view === undefined });
  }, [started, anchor, here, date, view, navigate, router]);

  useEffect(() => {
    if (!started || !event || !answer) return;
    if (date && !covers(answer, date)) return; // the window of that day is still on its way
    if (event) {
      const key = eventKeyOn(answer.instances, event, date);
      if (key) {
        useCalendarStore.getState().select(key);
        useNavigationStore.getState().setSidePanelOpen(true);
      } else if (!settled) return; // a cached answer may lack an event made a moment ago: wait for the server’s
    }
    void navigate({ search: (prev) => ({ ...prev, event: undefined }), replace: true });
  }, [started, date, event, answer, settled, navigate]);
}
