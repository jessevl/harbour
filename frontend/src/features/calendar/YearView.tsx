/**
 * @file YearView.tsx
 * @description The year: twelve mini-months, each day a button. A day with events is shaded by how busy it is (five steps) and carries one to four dots for the same step, so the shade is never the only signal; today is ringed in coral, a public holiday has a flag and a birthday a heart. A press opens that day in Day view; the arrow keys move between days (a week up and down; the year follows past its ends) and Enter opens the focused day. The grid is one roving tab stop. Phone and desktop share it; the months fill the width (two across on a phone).
 * Used by: the calendar page and the phone's Calendar tab, as a lazy chunk (named export, wrapped where it is loaded).
 */
import { useEffect, useRef } from "react";
import { LineIcon } from "@frameer/icons/LineIcon";
import type { CalCollection } from "@/api/davTypes";
import {
  dayOfMonth,
  longDayLabel,
  monthGrid,
  monthTitle,
} from "@/lib/calendarDates";
import type { Toggles } from "@/lib/calendarFilter";
import type { FirstDay } from "@/lib/firstDay";
import { busyLevel, moveDay, yearMonths } from "@/lib/yearView";
import { useYearData } from "./useYearData";

interface Props {
  anchor: string;
  today: string;
  tz: string;
  firstDay: FirstDay;
  collections: readonly CalCollection[];
  toggles: Toggles;
  /** A day was pressed: open it in Day view. */
  onDay: (day: string) => void;
  /** An arrow key moved to this day. */
  onFocusDay: (day: string) => void;
}

/** The shade of each busy step: a share of the ink on the paper, which keeps the number readable in both themes. */
const SHADE = [0, 6, 12, 18, 26] as const;
const INITIALS = (first: FirstDay) =>
  first === 0
    ? ["S", "M", "T", "W", "T", "F", "S"]
    : ["M", "T", "W", "T", "F", "S", "S"];

export function YearView({
  anchor,
  today,
  tz,
  firstDay,
  collections,
  toggles,
  onDay,
  onFocusDay,
}: Props) {
  const year = Number(anchor.slice(0, 4));
  const data = useYearData(year, tz, collections, toggles);
  const root = useRef<HTMLDivElement>(null);
  const moved = useRef(false);

  // After an arrow key the focus follows the anchor, which may be in another month or year.
  useEffect(() => {
    if (!moved.current) return;
    moved.current = false;
    root.current
      ?.querySelector<HTMLElement>(`[data-date="${anchor}"]`)
      ?.focus();
  }, [anchor]);

  const keys = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const next = moveDay(anchor, event.key);
    if (!next) return;
    event.preventDefault();
    moved.current = true;
    onFocusDay(next);
  };

  return (
    <div
      ref={root}
      onKeyDown={keys}
      data-testid="year-view"
      aria-busy={data.loading}
      className="grid grid-cols-1 gap-x-5 gap-y-4 px-[22px] pb-6 pt-4 md:grid-cols-3 lg:grid-cols-4"
    >
      {yearMonths(year).map((month) => (
        <section key={month} aria-label={monthTitle(month)}>
          <h3 className="mb-1.5 px-1 text-[13px] font-semibold text-[var(--ink)]">
            {monthTitle(month).replace(` ${year}`, "")}
          </h3>
          <div
            role="grid"
            aria-label={monthTitle(month)}
            className="grid grid-cols-7 gap-px"
          >
            <div role="row" aria-hidden="true" className="contents">
              {INITIALS(firstDay).map((initial, i) => (
                <span
                  key={i}
                  className="pb-0.5 text-center text-[10.5px] font-medium text-[var(--ink-2)]"
                >
                  {initial}
                </span>
              ))}
            </div>
            {monthGrid(month, firstDay).map((week) => (
              <div key={week[0]} role="row" className="contents">
                {week.map((day) => {
                  if (day.slice(0, 7) !== month.slice(0, 7))
                    return <span key={day} aria-hidden="true" />;
                  const count = data.counts.get(day) ?? 0;
                  const level = busyLevel(count);
                  const holiday = data.holidays.get(day) ?? [];
                  const birthday = data.birthdays.get(day) ?? [];
                  const words = [
                    count > 0
                      ? `${count} ${count === 1 ? "event" : "events"}`
                      : "nothing on",
                    ...holiday.map((h) => h.name),
                    ...birthday.map((b) => `${b.shortName}’s birthday`),
                  ].join(", ");
                  return (
                    <button
                      key={day}
                      type="button"
                      role="gridcell"
                      data-date={day}
                      data-level={level}
                      tabIndex={day === anchor ? 0 : -1}
                      aria-label={`${longDayLabel(day)}: ${words}`}
                      aria-current={day === today ? "date" : undefined}
                      title={words}
                      onClick={() => onDay(day)}
                      className={`relative flex h-8 lg:h-[26px] max-md:h-11 flex-col items-center justify-center rounded-md text-[12px] tabular-nums text-[var(--ink)] outline-none hover:ring-1 hover:ring-[var(--line-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${day === today ? "font-bold ring-2 ring-[var(--coral)]" : ""}`}
                      style={
                        level > 0
                          ? {
                              background: `color-mix(in srgb, var(--ink) ${SHADE[level]}%, transparent)`,
                            }
                          : undefined
                      }
                    >
                      <span aria-hidden="true">{dayOfMonth(day)}</span>
                      {level > 0 ? (
                        <span
                          aria-hidden="true"
                          className="absolute bottom-[3px] flex gap-[2px]"
                        >
                          {Array.from({ length: level }, (_, i) => (
                            <span
                              key={i}
                              className="h-[3px] w-[3px] rounded-full bg-[var(--ink)]"
                            />
                          ))}
                        </span>
                      ) : null}
                      {holiday.length > 0 ? (
                        <LineIcon
                          name="flag"
                          size={9}
                          className="absolute right-[2px] top-[2px] text-[var(--ink-2)]"
                        />
                      ) : null}
                      {birthday.length > 0 ? (
                        <LineIcon
                          name="heart"
                          size={9}
                          className="absolute left-[2px] top-[2px] text-[var(--ink-2)]"
                        />
                      ) : null}
                    </button>
                  );
                })}
              </div>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
