/**
 * @file LoadState.tsx
 * @description What the calendar shows while it has no window for the dates on screen: ui/LoadState with the calendar's words. After 200 ms placeholder bars (a window seen before shows at once and never gets here), or the server could not be reached and nothing is cached on this device yet (with Try again; offline it says "Not on this device yet", since the device holds this week to four weeks ahead and the month, not every week). A week that was seen before shows from the device, so this is only the first visit.
 * Used by: the calendar page and the phone's Calendar tab.
 */
import { useCalendarStore } from '@/stores/calendarStore';
import { LoadState as Load } from '@/ui/LoadState';

export function LoadState({ failed }: { failed: boolean }) {
  const reload = useCalendarStore((s) => s.reload);
  return (
    <Load
      failed={failed}
      label="Loading the calendar"
      rows={8}
      rowHeight={48}
      message="The calendar could not be loaded, and this device has not seen this week yet."
      offline="Not on this device yet. This week comes when you are back online."
      onRetry={() => void reload()}
    />
  );
}
