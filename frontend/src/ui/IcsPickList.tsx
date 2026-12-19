/**
 * @file IcsPickList.tsx
 * @description The pick list of a calendar file that came with a mail: one tickable row per event (title, when, where), the calendar to add them to (Family by default), and "Add N events". Events already in the calendar start unticked and say so; adding one updates it rather than doubling it. Nothing is added until the button is pressed.
 * The calendar's Import a calendar file uses it too, with its own calendars and no Family default (`familyDefault` off), and a list that may hold up to 300 events scrolls.
 * Used by: FindingCard, for an `ics` finding that is still offered, and ImportCalendarDialog.
 */
import { useState } from 'react';
import { Select, type SelectOption } from '@frameer/components';
import type { IcsPick } from '@/lib/mailFindings';

export interface IcsCalendar {
  id: string;
  name: string;
}

export interface IcsPickListProps {
  picks: readonly IcsPick[];
  /** Calendars the person can write; empty until they are known, then only the Family default is offered. */
  calendars: readonly IcsCalendar[];
  busy: boolean;
  /** `calendar` is a collection id, or "" for the Family calendar. */
  onAdd: (uids: string[], calendar: string) => void;
  /** Offer "Family calendar" ("") first and choose it; off, the first of `calendars` is chosen. On by default. */
  familyDefault?: boolean;
}

const FAMILY = '';

export function IcsPickList({ picks, calendars, busy, onAdd, familyDefault = true }: IcsPickListProps) {
  const [ticked, setTicked] = useState<ReadonlySet<string>>(() => new Set(picks.filter((p) => p.checked).map((p) => p.uid)));
  const [calendar, setCalendar] = useState(familyDefault ? FAMILY : (calendars[0]?.id ?? FAMILY));
  const options: SelectOption[] = [...(familyDefault ? [{ value: FAMILY, label: 'Family calendar' }] : []), ...calendars.map((c) => ({ value: c.id, label: c.name }))];
  const toggle = (uid: string) => {
    const next = new Set(ticked);
    if (next.has(uid)) next.delete(uid);
    else next.add(uid);
    setTicked(next);
  };
  const chosen = picks.filter((p) => ticked.has(p.uid)).map((p) => p.uid);
  const all = chosen.length === picks.length;
  return (
    <div data-testid="ics-picks" className="border-t border-[var(--line)] px-3 pb-3 pt-2">
      <ul aria-label="Events in the file" className="flex max-h-[50vh] flex-col overflow-y-auto">
        {picks.map((pick) => (
          <li key={pick.uid}>
            <label className="flex cursor-pointer items-start gap-2.5 rounded-[8px] px-1 py-1.5 hover:bg-[var(--hover)]">
              <input type="checkbox" checked={ticked.has(pick.uid)} onChange={() => toggle(pick.uid)} disabled={busy} className="mt-1 h-4 w-4 flex-shrink-0 accent-[var(--coral-strong)]" />
              <span className="min-w-0 flex-1">
                <span className="block text-[13.5px] font-medium leading-snug text-[var(--ink)]">{pick.title}</span>
                <span className="block text-[12.5px] leading-snug text-[var(--ink-2)]">
                  {[pick.when, pick.location].filter(Boolean).join(' · ')}
                  {pick.known ? ' · In the calendar, adding updates it' : ''}
                </span>
              </span>
            </label>
          </li>
        ))}
      </ul>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <div className="w-48">
          <Select value={calendar} onChange={setCalendar} options={options} aria-label="Add to calendar" fullWidth />
        </div>
        <button
          type="button"
          disabled={busy || chosen.length === 0}
          onClick={() => onAdd(chosen, calendar)}
          className="inline-flex h-8 items-center rounded-full bg-[var(--coral-strong)] px-3 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:cursor-not-allowed disabled:opacity-60"
        >
          {chosen.length === 1 ? 'Add 1 event' : `Add ${chosen.length} events`}
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => setTicked(all ? new Set() : new Set(picks.map((p) => p.uid)))}
          className="inline-flex h-8 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-semibold text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60"
        >
          {all ? 'Clear' : 'Select all'}
        </button>
      </div>
    </div>
  );
}
