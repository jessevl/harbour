/**
 * @file PhoneMonth.tsx
 * @description The phone's month: six weeks from the household's first day of the week, each day a 44 px or taller cell with its number (today in a coral disc, days of other months quieter) and, under it, how many events it has (DayCount, the desktop month's numeral; the care handoffs are not counted). No chips: on a phone a day's titles do not fit a seventh of the screen, and a number reads at a glance where dots had to be counted. A press on a day opens its list.
 * Used by: PhoneCalendar.
 */
import type { Instance } from '@/api/davTypes';
import { byDay } from '@/lib/calendarFilter';
import { eventCount, eventWords } from '@/lib/monthChips';
import { dayOfMonth, longDayLabel, monthGrid, weekdayShort } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { DayCount } from './MonthView';

interface Props {
  anchor: string;
  instances: readonly Instance[];
  today: string;
  onDay: (day: string) => void;
}

export function PhoneMonth({ anchor, instances, today, onDay }: Props) {
  const weeks = monthGrid(anchor, useCalendarStore((s) => s.firstDay));
  const grouped = byDay(instances, weeks.flat());
  const month = anchor.slice(0, 7);
  return (
    <div role="grid" aria-label="Month" className="border-y border-[var(--line)] bg-[var(--paper)] px-0.5 pb-1 pt-2">
      <div role="row" className="grid grid-cols-7 pb-1">
        {weeks[0]?.map((day) => (
          <span key={day} role="columnheader" className="text-center text-[11px] font-semibold uppercase tracking-[0.06em] text-[var(--ink-2)]">
            {weekdayShort(day).slice(0, 2)}
          </span>
        ))}
      </div>
      {weeks.map((week) => (
        <div key={week[0]} role="row" className="grid grid-cols-7 border-t border-[var(--line)]">
          {week.map((day) => {
            const count = eventCount(grouped.get(day) ?? []);
            const isToday = day === today;
            const inMonth = day.startsWith(month);
            return (
              <div key={day} role="gridcell">
                <button
                  type="button"
                  onClick={() => onDay(day)}
                  aria-current={isToday ? 'date' : undefined}
                  aria-label={`${longDayLabel(day)}${count > 0 ? `, ${eventWords(count)}` : ''}, open the day`}
                  className="flex min-h-[60px] w-full flex-col items-center gap-1 rounded-xl pt-1.5 outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] active:bg-[var(--hover)]"
                >
                  <span aria-hidden="true" className={`flex h-7 w-7 items-center justify-center rounded-full text-[15px] tabular-nums ${isToday ? 'bg-[var(--coral-strong)] font-bold text-white' : inMonth ? 'font-semibold text-[var(--ink)]' : 'text-[var(--ink-2)] opacity-70'}`}>
                    {dayOfMonth(day)}
                  </span>
                  <span aria-hidden="true" className={inMonth ? '' : 'opacity-60'}>
                    <DayCount count={count} />
                  </span>
                </button>
              </div>
            );
          })}
        </div>
      ))}
    </div>
  );
}
