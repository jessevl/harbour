/**
 * @file MonthView.tsx
 * @description The month: six weeks from the household's first day of the week (Monday or Sunday), each day a cell with its number (the current day in a coral disc, days of other months quieter), as many events as the cell's height holds as small chips (own and work meetings first, a day's care handoffs behind a small care glyph by the day number, the rest in a "+ N more" popover that lists everything of the day) in the event's colour (gray for an event for several, with a small dot per person; the car icon for one that needs the car, the clash mark when another needs it then) and  An open event is gray with "Who?"; context is a quiet gray line that does not open. Each row starts with its ISO week number: with Sunday first, the week of the row's Monday. Choosing a day opens it in the day view. Public holidays and birthdays show as quiet chips like the all-day row does. A chip of an event this person may change is dragged to another day's cell (it keeps its time; an all-day event stays all-day; a care plan's drop-off or pick-up stays on its day) and Alt and the arrow keys move it (left and right a day, up and down a week), through useDayDrag. An empty part of a cell has a right-click (or Menu key) menu with New event here, which opens the new-event popover for that day on a dashed ghost; Add care is not offered here, because the calendar has no Add care action (it opens in Care).
 * Each day says how many events it has as a small numeral at the end of its number's row (DayCount; the care handoffs are not counted, they have their glyph), so the month reads at a glance; the phone's month (PhoneMonth) shows only that.
 * Used by: the calendar page; DayCount by PhoneMonth.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { useEffect, useId, useMemo, useState, type ReactNode } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { Birthday, CalCollection, CalObject, Holiday, Instance } from '@/api/davTypes';
import { holidaysOn } from '@/lib/holidays';
import { byDay } from '@/lib/calendarFilter';
import { dayLabel, dayOfMonth, monthGrid, weekdayShort } from '@/lib/calendarDates';
import { rowWeek } from '@/lib/isoWeek';
import { eventCount, eventWords, monthItems } from '@/lib/monthChips';
import { useAuthStore } from '@/stores/authStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { dotPeople } from '@/lib/eventPeople';
import { hueVar } from '@/lib/hue';
import type { Person } from '@/api/types';
import type { DaySpan } from '@/lib/daySpan';
import { spanLabel } from '@/lib/daySpan';
import { CarMark } from '@/ui/CarMark';
import type { ChipEdit, DayDrop } from '@/ui/chipEdit';
import { PersonDots } from '@/ui/PersonDots';
import { lookOf, WHO, type Look, type Looks } from './looks';
import { MonthMore } from './MonthMore';
import { ScopePopover } from './ScopePopover';
import { useDayDrag } from './useDayDrag';

const NO_HOLIDAYS: readonly Holiday[] = [];
const NO_OBJECTS: readonly CalObject[] = [];
const NO_COLLECTIONS: readonly CalCollection[] = [];

interface Props {
  anchor: string;
  instances: readonly Instance[];
  birthdays: readonly Birthday[];
  /** The public holidays shown, as quiet chips like birthdays. */
  holidays?: readonly Holiday[];
  people: readonly Person[];
  today: string;
  onOpen: (key: string) => void;
  onDay: (day: string) => void;
  /** How each instance is drawn (kind and car clash); every instance is yours without it. */
  looks?: Looks;
  /** The right-click menu of an event (useEventMenus); without it the browser's own menu shows. */
  menuFor?: (instance: Instance) => ContextMenuItem[];
  /** The objects and calendars of the instances and the household's zone: what moving a chip to another day needs to write. */
  objects?: readonly CalObject[];
  collections?: readonly CalCollection[];
  tz?: string;
  /** New event here (an empty cell's menu): the page opens the new-event popover for that day. */
  onNewEvent?: (day: string) => void;
  /** The day a new event is being written for, drawn as a dashed ghost in its cell (the popover hangs on it). */
  ghost?: DaySpan | null;
}

function MonthChip({ instance, people, look, onOpen, menu, edit }: { instance: Instance; people: readonly Person[]; look: Look; onOpen: (key: string) => void; menu?: (() => ContextMenuItem[]) | undefined; edit?: ChipEdit | undefined }) {
  const hint = useId();
  const context = useContextMenu(() => menu?.() ?? [], { label: `Actions for ${instance.summary}` });
  const hue = look.kind === 'open' ? 'gray' : instance.hue;
  return (
    <>
      <button
        type="button"
        onClick={() => onOpen(instance.key)}
        data-key={instance.key}
        {...context.triggerProps}
        {...(edit ? { ...edit.props, 'aria-describedby': hint } : {})}
        onKeyDown={(event) => {
          edit?.props.onKeyDown?.(event);
          if (!event.defaultPrevented) context.triggerProps.onKeyDown(event);
        }}
        data-kind={look.kind}
        className={`flex min-w-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-left text-[11.5px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral)] ${edit?.dimmed ? 'opacity-40' : ''} ${context.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
        style={{ background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink') }}
      >
        <span className="min-w-0 truncate" style={{ flexShrink: 1, minWidth: '4ch' }}>
          {instance.summary}
        </span>
        {look.kind === 'open' ? <span className="flex-shrink-0 font-semibold">{WHO}</span> : null}
        {instance.car ? <CarMark size={12} clash={look.clash} /> : null}
        {look.kind === 'open' ? null : <PersonDots people={dotPeople(instance, people)} size={13} ring={hueVar(hue, 'fill')} srText />}
      </button>
      {edit ? (
        <span id={hint} className="sr-only">
          {edit.hint}
        </span>
      ) : null}
      {context.menu}
    </>
  );
}

/** A day's cell: it takes a dropped chip, rings while one is over it, and has its own menu on the empty part (New event here) that the chips' own menus take over where they have one. */
function DayCell({ day, drop, onNew, children }: { day: string; drop: DayDrop; onNew?: ((day: string) => void) | undefined; children: ReactNode }) {
  const context = useContextMenu(() => (onNew ? [{ id: 'new-event', label: 'New event here', line: 'calendar', onClick: () => onNew(day) }] : []), { label: `Actions for ${dayLabel(day)}` });
  return (
    <div
      role="gridcell"
      data-day={day}
      {...context.triggerProps}
      {...drop.cellProps(day)}
      className={`flex min-h-[var(--month-cell,120px)] min-w-0 flex-col gap-0.5 border-l border-[var(--line)] p-1.5 ${drop.over === day ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_2px_var(--coral)]' : ''}`}
    >
      {children}
      {context.menu}
    </div>
  );
}

/** How many events a day has (lib/monthChips eventCount), as a small numeral in a quiet pill (none for a day without events): the month read at a glance, before the chips. Holidays, birthdays and the care handoffs are not counted. */
export function DayCount({ count, className = '' }: { count: number; className?: string }) {
  if (count === 0) return null;
  return (
    <span data-testid="day-count" title={eventWords(count)} className={`inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-[var(--paper-3)] px-[5px] text-[11px] font-semibold tabular-nums leading-none text-[var(--ink-2)] ${className}`}>
      <span aria-hidden="true">{count}</span>
      <span className="sr-only">{eventWords(count)}</span>
    </span>
  );
}

/** The height of a chip line and the part of a cell the day number takes. */
const LINE_PX = 21;
/** The cell's height: the screen's height shared by six rows (never under 120), so a tall screen shows more chips. */
function useCellHeight(): number {
  const [height, setHeight] = useState(() => (typeof window === 'undefined' ? 0 : window.innerHeight));
  useEffect(() => {
    const on = () => setHeight(window.innerHeight);
    window.addEventListener('resize', on);
    return () => window.removeEventListener('resize', on);
  }, []);
  return Math.max(120, Math.floor((height - 170) / 6));
}
/** A narrow column ahead of the seven days that names the row's ISO week. */
const ROW_GRID = 'grid grid-cols-[2.25rem_repeat(7,minmax(0,1fr))]';

export function MonthView({ anchor, instances: listed, birthdays, holidays = NO_HOLIDAYS, people, today, onOpen, onDay, looks, menuFor, objects = NO_OBJECTS, collections = NO_COLLECTIONS, tz = 'UTC', onNewEvent, ghost }: Props) {
  const weeks = monthGrid(anchor, useCalendarStore((s) => s.firstDay));
  const days = weeks.flat();
  // A chip is dragged to another day's cell (Alt and the arrow keys move it too); it shows on its new day at once.
  const dayDrag = useDayDrag({ instances: listed, objects, collections, tz, axis: 'week' });
  const grouped = byDay(dayDrag.shown(listed), days);
  const month = anchor.slice(0, 7);
  const cellHeight = useCellHeight();
  const me = useAuthStore((s) => s.me?.id ?? null);
  const byCollection = useMemo(() => new Map(collections.map((collection) => [collection.id, collection])), [collections]);

  return (
    <div className="px-[22px] pb-6 pt-3.5" role="grid" aria-label="Month" style={{ ['--month-cell' as string]: `${cellHeight}px` }}>
      <div role="row" className={`${ROW_GRID} pb-2`}>
        <span role="columnheader" className="sr-only">
          Week
        </span>
        <span aria-hidden="true" />
        {weeks[0]?.map((day) => (
          <span key={day} role="columnheader" className="px-2 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
            {weekdayShort(day)}
          </span>
        ))}
      </div>
      {weeks.map((week) => (
        <div key={week[0]} role="row" className={`${ROW_GRID} border-t border-[var(--line)]`}>
          <span role="rowheader" aria-label={`Week ${rowWeek(week[0] ?? anchor)}`} title={`Week ${rowWeek(week[0] ?? anchor)}`} className="pr-1 pt-2.5 text-right text-[11px] font-semibold tabular-nums text-[var(--ink-2)]">
            {rowWeek(week[0] ?? anchor)}
          </span>
          {week.map((day) => {
            const items = grouped.get(day) ?? [];
            const birthdaysOfDay = birthdays.filter((b) => b.date === day);
            const holidaysOfDay = holidaysOn(day, holidays);
            const lines = Math.max(1, Math.floor((cellHeight - 30) / LINE_PX) - holidaysOfDay.length - birthdaysOfDay.length);
            const { chips, handoffs, all, more } = monthItems(items, byCollection, me, lines);
            const isToday = day === today;
            return (
              <DayCell key={day} day={day} drop={dayDrag} onNew={onNewEvent}>
                <div className="mb-0.5 flex items-center gap-0.5">
                <button
                  type="button"
                  onClick={() => onDay(day)}
                  aria-label={`${new Date(`${day}T00:00:00Z`).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' })}, open the day`}
                  aria-current={isToday ? 'date' : undefined}
                  className={`flex h-6 w-6 items-center justify-center rounded-full text-[13px] tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${isToday ? 'bg-[var(--coral-strong)] font-bold text-white' : day.startsWith(month) ? 'font-medium text-[var(--ink)]' : 'text-[var(--ink-2)]'}`}
                >
                  {dayOfMonth(day)}
                </button>
                {handoffs.length > 0 ? (
                  <MonthMore day={day} items={all} label={<LineIcon name="car" size={12} />} ariaLabel={`${handoffs.length} ${handoffs.length === 1 ? 'handoff' : 'handoffs'}, open the day's list`} onOpen={onOpen} className="flex h-5 w-5 items-center justify-center rounded-full text-[var(--ink-2)] opacity-60 outline-none hover:bg-[var(--hover)] hover:opacity-100 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] pointer-coarse:h-8 pointer-coarse:w-8" />
                ) : null}
                <DayCount count={eventCount(items)} className="ml-auto" />
                </div>
                {holidaysOfDay.map((h) => (
                  <div key={`${h.date}-${h.name}`} title={h.note || undefined} className="truncate rounded-md bg-[var(--paper-3)] px-1.5 py-0.5 text-[11.5px]">
                    {h.name}
                    {h.note ? <span className="sr-only">, {h.note}</span> : null}
                  </div>
                ))}
                {birthdaysOfDay.map((b) => (
                  <div key={b.card} className="truncate rounded-md bg-[var(--paper-3)] px-1.5 py-0.5 text-[11.5px]">
                    {b.shortName}’s birthday
                  </div>
                ))}
                {chips.map((chip) => {
                  const instance = chip.instance;
                  const look = lookOf(looks, instance.key);
                  if (look.kind === 'context') {
                    return (
                      <div key={instance.key} data-kind="context" className="truncate rounded-md border border-dashed border-[var(--line-2)] bg-[var(--paper-3)] px-1.5 py-px text-[11.5px] text-[var(--ink)]">
                        {instance.summary}
                      </div>
                    );
                  }
                  return <MonthChip key={instance.key} instance={instance} people={people} look={look} onOpen={onOpen} menu={menuFor ? () => menuFor(instance) : undefined} edit={dayDrag.chipOf(instance, day)} />;
                })}
                {more > 0 ? (
                  <MonthMore day={day} items={all} label={`+ ${more} more`} onOpen={onOpen} className="self-start px-1.5 text-[11.5px] text-[var(--ink-2)] outline-none hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" />
                ) : null}
                {ghost && ghost.day === day ? (
                  <div data-testid="drag-ghost" aria-hidden="true" className="pointer-events-none rounded-md border-2 border-dashed border-[var(--coral)] bg-[var(--coral-soft)] px-1.5 py-0.5 text-[11.5px] font-semibold text-[var(--coral-ink)]">
                    {spanLabel(ghost)}
                  </div>
                ) : null}
              </DayCell>
            );
          })}
        </div>
      ))}
      {dayDrag.ask ? <ScopePopover blockKey={dayDrag.ask} onChoose={dayDrag.choose} onCancel={dayDrag.cancel} /> : null}
    </div>
  );
}
