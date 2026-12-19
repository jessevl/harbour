/**
 * @file CalendarBarTools.tsx
 * @description The two parts of the calendar's docked bar that are more than a button: the period group (previous, the period's title, next and a small Today button, in one bordered pill) and the view menu (a button with the current view's icon and name, and a menu of the six views, each with its icon and a check on the current one, and Print the week or Print the month where the view is one; Frameer's click-triggered ContextMenu, so it has the menu keys).
 * Used by: useCalendarTools.
 */
import { useLayoutEffect, useRef, useState } from "react";
import {
  ChromeIcon,
  ContextMenu,
  type ContextMenuItem,
} from "@frameer/components";
import { LineIcon, type LineName } from "@frameer/icons/LineIcon";
import { printLabel } from "@/lib/printSheet";
import { useCalendarPrefs } from "@/stores/calendarPrefsStore";
import { SecondZonePicker } from "./SecondZonePicker";
import type { CalendarView } from "@/stores/calendarStore";

const VIEWS: ReadonlyArray<{
  id: CalendarView;
  label: string;
  line: LineName;
}> = [
  { id: "day", label: "Day", line: "day" },
  { id: "week", label: "Week", line: "week" },
  { id: "month", label: "Month", line: "month" },
  { id: "lanes", label: "Lanes", line: "lanes" },
  { id: "year", label: "Year", line: "calendarrange" },
  { id: "agenda", label: "Agenda", line: "agenda" },
];

const STEP =
  "flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]";
const TODAY =
  "h-7 flex-shrink-0 rounded-full border border-[var(--line-2)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]";
const VIEW_BUTTON =
  "inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-expanded:bg-[var(--hover)] @max-[720px]/bar:px-2.5";

export interface PeriodProps {
  period: string;
  /** The period's title in the forms that may fit, longest first. */
  titles: readonly string[];
  onPrev: () => void;
  onNext: () => void;
  onToday: () => void;
}

export interface ViewProps {
  view: CalendarView;
  onView: (view: CalendarView) => void;
  /** Prints the shown week or month (offered where the window is one: Week, Lanes, Month and Year). */
  onPrint?: (() => void) | undefined;
}

/** The title in the longest of its forms that fits the width the bar gives it (a fixed width per bar size), so it is never cut mid-word. */
function FitTitle({ titles }: { titles: readonly string[] }) {
  const box = useRef<HTMLSpanElement>(null);
  const probes = useRef<Array<HTMLSpanElement | null>>([]);
  const [pick, setPick] = useState(0);
  const key = titles.join("|");
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const fit = () => {
      const room = el.clientWidth - 8;
      const at = probes.current.findIndex((p, i) => i < titles.length && p !== null && p.offsetWidth <= room);
      setPick(at === -1 ? titles.length - 1 : at);
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(el);
    return () => watch.disconnect();
  }, [key, titles.length]);
  return (
    <span
      ref={box}
      aria-live="polite"
      className="relative block w-[14.5rem] flex-shrink-0 overflow-hidden whitespace-nowrap px-1 text-center text-[13px] font-semibold text-[var(--ink)] @max-[1100px]/bar:w-[9.25rem] @max-[860px]/bar:w-[6.75rem] @max-[820px]/bar:w-[6.25rem]"
    >
      <span>{titles[Math.min(pick, titles.length - 1)]}</span>
      {titles.map((t, i) => (
        // The probes carry their text in a pseudo-element: they are measured, never read.
        <span key={t} ref={(n) => { probes.current[i] = n; }} data-t={t} aria-hidden="true" className="invisible absolute left-0 top-0 whitespace-nowrap before:content-[attr(data-t)]" />
      ))}
    </span>
  );
}

/** The previous / title / next / Today group. */
export function PeriodGroup({
  period,
  titles,
  onPrev,
  onNext,
  onToday,
}: PeriodProps) {
  return (
    <div
      role="group"
      aria-label="Period"
      className="mr-2 inline-flex h-9 min-w-0 items-center gap-0.5 rounded-full border border-[var(--line-2)] px-0.5"
    >
      <button
        type="button"
        onClick={onPrev}
        aria-label={`Previous ${period}`}
        className={STEP}
      >
        <ChromeIcon name="chevronLeft" className="h-4 w-4" />
      </button>
      <FitTitle titles={titles} />
      <button
        type="button"
        onClick={onNext}
        aria-label={`Next ${period}`}
        className={STEP}
      >
        <ChromeIcon name="chevronLeft" className="h-4 w-4 rotate-180" />
      </button>
      <button type="button" onClick={onToday} className={TODAY}>
        Today
      </button>
    </div>
  );
}

/** The view button: the current view's icon and name, with the menu of views under it (each with its icon, the current one checked). */
export function ViewMenu({ view, onView, onPrint }: ViewProps) {
  const current = VIEWS.find((v) => v.id === view) ?? {
    id: view,
    label: "Week",
    line: "week" as const,
  };
  const items: ContextMenuItem[] = VIEWS.map((v) => ({
    id: v.id,
    label: v.label,
    line: v.line,
    checked: v.id === view,
    onClick: () => onView(v.id),
  }));
  const print = printLabel(view);
  if (view === "day" || view === "week")
    items.push({
      id: "second-zone",
      label: "Second time zone…",
      line: "globe",
      divider: true,
      onClick: () => useCalendarPrefs.getState().setZonePicker("view"),
    });
  if (onPrint && print)
    items.push({
      id: "print",
      label: print,
      line: "print",
      divider: true,
      onClick: onPrint,
    });
  return (
    <>
      <ContextMenu
        items={items}
        trigger="click"
        label="View"
        className="mr-2 inline-flex"
      >
        <button
          type="button"
          aria-label={`View: ${current.label}`}
          aria-haspopup="menu"
          title="View"
          className={VIEW_BUTTON}
        >
          <LineIcon name={current.line} size={18} inherit />
          <span aria-hidden="true" className="@max-[860px]/bar:hidden">
            {current.label}
          </span>
          <ChromeIcon
            name="chevronDown"
            size={12}
            strokeWidth={2}
            aria-hidden="true"
            className="text-[var(--ink-3)]"
          />
        </button>
      </ContextMenu>
      <SecondZonePicker />
    </>
  );
}
