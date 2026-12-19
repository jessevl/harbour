/**
 * @file PhoneHandoffs.tsx
 * @description A day's care handoffs of one kind as one row on the phone's day list: "Drop-offs 08:15 · Pip, Nina, Tim", which opens to the single rows when tapped, so the day is not a wall of "Pick up Pip" lines. It follows the care-handoff switch and the view (Mine and Work hide the handoffs before they get here).
 * Used by: the phone's Calendar tab.
 */
import { useState, type ReactNode } from 'react';
import { ChromeIcon } from '@frameer/components';
import type { Person } from '@/api/types';
import { clock } from '@/lib/calendarDates';
import { handoffPeople, type DayRow } from './phoneDay';

interface Props {
  handoff: 'drop' | 'pick';
  rows: readonly DayRow[];
  people: readonly Person[];
  /** One single row, as the day list draws it. */
  renderRow: (row: DayRow) => ReactNode;
}

export function PhoneHandoffs({ handoff, rows, people, renderRow }: Props) {
  const [open, setOpen] = useState(false);
  const first = rows[0]?.instance;
  const names = [...new Set(rows.flatMap((row) => handoffPeople(row.instance)))].map((id) => people.find((p) => p.id === id)?.name ?? '').filter((name) => name !== '');
  const label = handoff === 'drop' ? 'Drop-offs' : 'Pick-ups';
  const past = rows.every((row) => row.past);
  return (
    <>
      <li data-testid="handoff-group" data-past={past ? '' : undefined} className={`border-b border-[var(--line)] last:border-b-0 ${past ? 'opacity-60' : ''}`}>
        <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className="flex min-h-[44px] w-full min-w-0 items-center gap-2.5 px-3 py-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          <span className="w-11 flex-shrink-0 font-mono text-[13px] text-[var(--ink-2)]">{first ? clock(first.start) : ''}</span>
          <span className="min-w-0 flex-1 truncate text-[14px] text-[var(--ink-2)]">
            <span className="font-semibold text-[var(--ink)]">{label}</span>
            {names.length > 0 ? ` · ${names.join(', ')}` : ''}
          </span>
          <ChromeIcon name="chevronLeft" className={`h-4 w-4 flex-shrink-0 text-[var(--ink-2)] ${open ? '-rotate-90' : 'rotate-180'}`} />
        </button>
      </li>
      {open ? rows.map((row) => renderRow(row)) : null}
    </>
  );
}
