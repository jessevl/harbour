/**
 * @file DragPopover.tsx
 * @description The popover that opens beside a slot dragged on the week: a title with a coral underline, when ("Wed 11 Nov · 16:45 to 18:15"; an end before the start, or a slot dragged to the bottom of the day, ends the next day and says "next day", TimeSpanFields), For (the household's avatars, selected ones ringed in coral), the dashed chips Place and Repeat, "More options" for the full panel, and Save with Enter. Once people are chosen, their free and busy time around the slot shows under For. Escape closes it and drops the slot. Given the days of a quick add in the all-day row instead of a slot, it is the all-day form: the same without the free and busy, the days in words ("Wed 11 – Fri 13 Nov") in place of the times, and Save writes a date start and an exclusive date end (a day after the last).
 * Used by: the calendar page.
 */
import { useEffect, useMemo, useState } from 'react';
import { autoUpdate, flip, offset, shift, useFloating } from '@floating-ui/react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { EventFields } from '@/api/davTypes';
import type { Person } from '@/api/types';
import type { EventDraft } from '@/stores/calendarStore';
import { addDays, dayLabel, wallAt } from '@/lib/calendarDates';
import { spanLabel, type DaySpan } from '@/lib/daySpan';
import { describeRepeat } from '@/lib/repeatWords';
import { PersonToggles } from '@/ui/PersonChip';
import { FreeBusy } from './FreeBusy';
import { TimeSpanFields } from './TimeSpanFields';
import type { Slot } from './layout';
import { usePlanningDay } from './usePlanningDay';
import { forChoices } from '@/lib/eventPeople';
import { defaultCalendar } from '@/lib/calendarDefault';

interface Props {
  /** The hours dragged out, or ... */
  slot?: Slot | undefined;
  /** ... the days of the all-day row. One of the two. */
  days?: DaySpan | undefined;
  people: readonly Person[];
  /** The household's zone: the event keeps its TZID. */
  tz: string;
  onSave: (event: EventFields) => void;
  onMore: (draft: EventDraft) => void;
  onClose: () => void;
}

const WEEKDAY_CODES = ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA'];
const DASH = 'inline-flex h-[30px] items-center gap-1.5 rounded-full border-[1.5px] border-dashed px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';


/** The repeat choices the chip cycles through: none, every week on this weekday, every day, every month. */
function repeatChoices(day: string): string[] {
  const weekday = WEEKDAY_CODES[new Date(`${day}T00:00:00Z`).getUTCDay()] ?? 'MO';
  return ['', `FREQ=WEEKLY;BYDAY=${weekday}`, 'FREQ=DAILY', 'FREQ=MONTHLY'];
}

export function DragPopover({ slot, days, people, tz, onSave, onMore, onClose }: Props) {
  const [title, setTitle] = useState('');
  const [forIds, setForIds] = useState<string[]>([]);
  const [place, setPlace] = useState<string | null>(null);
  const [repeatIndex, setRepeatIndex] = useState(0);
  // The dragged hours can be corrected here before saving; `to` past 1440 is on the next day.
  const [hours, setHours] = useState({ from: slot?.from ?? 0, to: slot?.to ?? 0 });
  const first = slot?.day ?? days?.day ?? '';
  // Free and busy is for hours only; an empty day loads nothing.
  const planning = usePlanningDay(slot ? slot.day : '');
  // The slot's ghost in the grid is the anchor. A virtual reference reads it when asked, so no state follows it.
  const reference = useMemo(() => {
    const ghost = () => document.querySelector('[data-testid="drag-ghost"]');
    return { getBoundingClientRect: () => ghost()?.getBoundingClientRect() ?? new DOMRect(), get contextElement() { return ghost() ?? undefined; } };
  }, []);
  const {
    refs: { setFloating, setPositionReference },
    floatingStyles,
  } = useFloating({ placement: 'right-start', middleware: [offset(12), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  useEffect(() => setPositionReference(reference), [reference, setPositionReference]);

  const rrule = repeatChoices(first)[repeatIndex] ?? '';
  const fields = (): EventFields => ({
    summary: title.trim(),
    ...(slot
      ? { start: { dateTime: wallAt(slot.day, hours.from), tzid: tz }, end: { dateTime: wallAt(slot.day, hours.to), tzid: tz } }
      : { start: { date: first }, end: { date: addDays(days?.endDay ?? first, 1) } }),
    ...(forIds.length > 0 ? { for: forIds } : {}),
    ...(place ? { location: place } : {}),
    ...(rrule ? { rrule } : {}),
  });
  const save = () => {
    if (title.trim() !== '') onSave(fields());
  };
  const more = () =>
    onMore({ title, day: first, from: slot ? hours.from : null, to: slot ? hours.to : null, ...(days && days.endDay > days.day ? { endDay: days.endDay } : {}), for: forIds, location: place ?? '', rrule, calendar: defaultCalendar() });

  return (
    <div
      ref={setFloating}
      style={floatingStyles}
      role="dialog"
      aria-label="New event"
      onKeyDown={(event) => {
        if (event.key === 'Escape') {
          event.stopPropagation();
          onClose();
        }
      }}
      className="z-40 flex w-[330px] flex-col gap-2.5 rounded-[20px] border border-[var(--line)] bg-[var(--paper)] p-3.5 shadow-[var(--shadow-float)]"
    >
      <input
        autoFocus
        value={title}
        onChange={(event) => setTitle(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            save();
          }
        }}
        aria-label="Title"
        placeholder="Title"
        className="border-b border-[var(--line-2)] bg-transparent pb-1 text-lg font-semibold text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]"
      />
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px] text-[var(--ink-2)]">
        <LineIcon name="calendar" size={15} />
        {slot ? (
          <>
            <span>{dayLabel(slot.day)}</span>
            <TimeSpanFields hideLabels value={hours} onChange={setHours} />
          </>
        ) : days ? (
          spanLabel(days)
        ) : null}
      </div>
      <div className="flex items-center gap-2">
        <span className="text-[12.5px] text-[var(--ink-2)]">For</span>
        <PersonToggles people={forChoices(people, forIds)} selected={forIds} onToggle={(id) => setForIds((ids) => (ids.includes(id) ? ids.filter((i) => i !== id) : [...ids, id]))} />
      </div>
      {slot && forIds.length > 0 ? <FreeBusy day={slot.day} from={hours.from} to={Math.min(hours.to, 1440)} who={forIds} people={people} instances={planning.instances} collections={planning.collections} compact /> : null}
      <div className="flex flex-wrap gap-1.5">
        {place === null ? (
          <button type="button" onClick={() => setPlace('')} className={`${DASH} border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]`}>
            <LineIcon name="places" size={14} />
            Place
          </button>
        ) : (
          <input autoFocus value={place} onChange={(event) => setPlace(event.target.value)} aria-label="Place" placeholder="Place" className="h-[30px] w-32 rounded-full border border-[var(--line-2)] bg-transparent px-3 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" />
        )}
        <button type="button" onClick={() => setRepeatIndex((i) => (i + 1) % 4)} className={`${DASH} border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]`}>
          <LineIcon name="calendar" size={14} />
          {rrule ? describeRepeat(rrule) : 'Repeat'}
        </button>
      </div>
      <div className="mt-0.5 flex items-center gap-2">
        <button type="button" onClick={more} className="h-8 rounded-full px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          More options
        </button>
        <span className="flex-1" />
        <button
          type="button"
          onClick={save}
          disabled={title.trim() === ''}
          className="inline-flex h-8 items-center gap-1.5 rounded-full bg-[var(--coral-strong)] px-3 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50"
        >
          Save <span aria-hidden="true">↵</span>
        </button>
      </div>
    </div>
  );
}
