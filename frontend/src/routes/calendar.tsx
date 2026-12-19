/**
 * @file calendar.tsx
 * @description The `/calendar` route: the calendar on the stage. The router splits the page into its own chunk, so the grid, the typed-entry parser and the popover stay out of the entry bundle. `?date&event` opens an event (calendarSearch).
 */
import { createFileRoute } from '@tanstack/react-router';
import { CalendarPage } from '@/features/calendar/CalendarPage';
import { calendarSearch } from '@/lib/calendarSearch';

// The loader starts the first window's fetch and does not wait for it; the dynamic import keeps the sync layer out of the entry chunk.
export const Route = createFileRoute('/calendar')({
  validateSearch: calendarSearch,
  component: CalendarPage,
  loader: () => {
    void import('@/sync/warm').then((m) => m.warmCalendar());
  },
});
