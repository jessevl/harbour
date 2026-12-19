/**
 * @file useCalendarTools.tsx
 * @description The calendar's controls in the docked bar, in three parts: one compact group that holds previous, the period's title, next and a small Today button; the view menu (a button showing the current view's icon and name, and a menu of Day / Week / Month / Lanes / Agenda, each with its icon and a check on the current one); and the coral New event button. They are registered as stage tools while the calendar is open, so the bar stays the shell's and the calendar only says what goes in it. There is no event search here: search is the shell's (the rail's Search button).
 * Used by: the calendar page.
 */
import { useMemo } from 'react';
import { ChromeIcon } from '@frameer/components';
import { type StageTool } from '@frameer/shell/parts';
import type { CalendarView } from '@/stores/calendarStore';
import { PeriodGroup, ViewMenu } from './CalendarBarTools';
import { ViewModeSwitch } from './ViewModeSwitch';

interface Handlers {
  view: CalendarView;
  period: string;
  /** What the shown period is called ("9 – 15 Nov 2026"); empty while the window loads. */
  /** The period's title in the forms that may fit, longest first. */
  titles: readonly string[];
  onView: (view: CalendarView) => void;
  onPrev: () => void;
  onNext: () => void;
  onToday: () => void;
  onNew: () => void;
  onPrint?: () => void;
}

const noop = () => undefined;

export function useCalendarTools({ view, period, titles, onView, onPrev, onNext, onToday, onNew, onPrint }: Handlers): StageTool[] {
  return useMemo(
    () => [
      { id: 'cal-period', label: `Previous ${period}`, line: 'calendar', onClick: noop, node: <PeriodGroup period={period} titles={titles} onPrev={onPrev} onNext={onNext} onToday={onToday} /> },
      { id: 'cal-view', label: 'View', line: 'calendar', onClick: noop, node: <ViewMenu view={view} onView={onView} onPrint={onPrint} /> },
      { id: 'cal-mode', label: 'Everything, Mine or Work', line: 'calendar', onClick: noop, node: <ViewModeSwitch /> },
      {
        id: 'cal-new',
        label: 'New event',
        line: 'new',
        onClick: noop,
        node: (
          <button type="button" onClick={onNew} className="mr-1 inline-flex h-9 items-center gap-[7px] rounded-full bg-[var(--coral-strong)] px-3.5 @max-[820px]/bar:gap-0 @max-[820px]/bar:px-2.5 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            <ChromeIcon name="plus" size={18} />
            <span className="@max-[820px]/bar:sr-only">New event</span>
          </button>
        ),
      },
    ],
    [view, period, titles, onView, onPrev, onNext, onToday, onNew, onPrint],
  );
}
