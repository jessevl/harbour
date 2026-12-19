/**
 * @file PrintSheet.tsx
 * @description The calendar on paper: the shown Week (seven columns) or Month (six rows of seven) as a plain black-on-white sheet, with each day's holidays, birthdays and events (time, title, the initials of the people), no chrome and no colour. It is a sheet on the body that shows only on paper (print.css); `usePrintCalendar` puts it up, marks the body, calls `window.print()` and takes it down after the dialog closes, so the screen never shows it.
 * Used by: the calendar page, from the View menu's Print item.
 */
import { useEffect, useMemo } from 'react';
import { createPortal } from 'react-dom';
import type { Birthday, Holiday, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { dayLabel, dayOfMonth, monthTitle, periodTitle, weekdayShort } from '@/lib/calendarDates';
import { printDays, type PrintDay } from '@/lib/printSheet';

export type PrintMode = 'week' | 'month';

interface Props {
  mode: PrintMode;
  days: readonly string[];
  /** The first day of the window's range and the day after its last, for the title. */
  from: string;
  to: string;
  /** A day of the month a month sheet is for (days outside it print quieter). */
  anchor: string;
  instances: readonly Instance[];
  people: readonly Person[];
  holidays: readonly Holiday[];
  birthdays: readonly Birthday[];
  onDone: () => void;
}

function DayCell({ day, mode, out }: { day: PrintDay; mode: PrintMode; out: boolean }) {
  return (
    <section data-testid="print-day" data-day={day.day} className={`min-h-0 border border-black p-1 [break-inside:avoid] ${out ? 'opacity-60' : ''}`}>
      <h2 className="mb-0.5 text-[10pt] font-bold">{mode === 'week' ? dayLabel(day.day) : `${weekdayShort(day.day)} ${dayOfMonth(day.day)}`}</h2>
      {day.holidays.map((name) => (
        <p key={name} className="text-[8.5pt] italic">{name}</p>
      ))}
      {day.birthdays.map((name) => (
        <p key={name} className="text-[8.5pt] italic">{name}</p>
      ))}
      <ul className="m-0 list-none p-0">
        {day.items.map((item) => (
          <li key={item.key} className="flex gap-1 text-[8.5pt] leading-tight">
            <span className="flex-shrink-0 tabular-nums">{item.time === 'All day' ? '' : item.time}</span>
            <span className="min-w-0">
              {item.title}
              {item.who ? <b className="ml-1 font-semibold">({item.who})</b> : null}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function PrintSheet({ mode, days, from, to, anchor, instances, people, holidays, birthdays, onDone }: Props) {
  const rows = useMemo(() => printDays(days, instances, people, holidays, birthdays), [days, instances, people, holidays, birthdays]);
  const title = mode === 'month' ? monthTitle(anchor) : periodTitle(from, to);

  // The dialog opens once the sheet is in the page; the sheet goes when it closes (or is cancelled).
  useEffect(() => {
    document.body.dataset.printing = 'calendar';
    const done = () => {
      delete document.body.dataset.printing;
      onDone();
    };
    window.addEventListener('afterprint', done, { once: true });
    const id = window.setTimeout(() => window.print(), 50);
    return () => {
      window.clearTimeout(id);
      window.removeEventListener('afterprint', done);
      delete document.body.dataset.printing;
    };
  }, [onDone]);

  return createPortal(
    <div data-print-sheet="" data-testid="print-sheet" data-mode={mode} className="font-sans">
      <h1 className="mb-1.5 text-[14pt] font-bold">{title}</h1>
      <div className="grid grid-cols-7 gap-0" style={{ gridAutoRows: mode === 'month' ? '1fr' : undefined }}>
        {rows.map((day) => (
          <DayCell key={day.day} day={day} mode={mode} out={mode === 'month' && day.day.slice(0, 7) !== anchor.slice(0, 7)} />
        ))}
      </div>
      <p className="mt-1 text-[8pt] opacity-70">Printed from Harbour</p>
    </div>,
    document.body,
  );
}
