/**
 * @file TimeGrid.tsx
 * @description The day and week grid: day headers with the current day in coral, the all-day row (with public holidays and birthdays), 24 hours of columns at 50 px an hour with the events laid out in one pass, the red-coral line of the current time, and pinned under the hours the Family band (FamilyBand: one slim line per day, opening to the Care rows and the dinner row). The header and the all-day row stick at the top and the Family band at the bottom while the hours scroll in the page's scroll container, on the translucent material of floating chrome (on a phone the shell draws it behind the day names and the all-day row, with the period header's). Dragging on an empty column (mouse or pen) makes a slot in 15-minute steps and tells the page, which opens the popover; a press or a drag across the all-day row's cells makes an all-day event over those days the same way. A block this person may change is dragged to another time or day, and its bottom edge changes its end (useBlockEdit); an event over midnight is carried by any of its day parts and its top edge changes its start; an all-day chip is dragged to another day of the all-day row and the edge of its last day's chip changes the last day (useDayDrag); Alt and the arrow keys move either; the dashed move slot shows where it lands, with the busy time of the event's people on that day shaded and named on the slot. Context items are gray blocks and all-day bands that cannot be opened or moved; an open event is gray with "Who?"; an event that needs the car while another does carries the clash mark.
 * Used by: the calendar page for the day and week views.
 */
import { Fragment, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react';
import type { ContextMenuItem } from '@frameer/components';
import type { Birthday, CalCollection, CalObject, Holiday, Instance, Meal } from '@/api/davTypes';
import { holidaysOn } from '@/lib/holidays';
import type { Person } from '@/api/types';
import { byDay } from '@/lib/calendarFilter';
import { clockOf, dayOfMonth, durationLabel, longDayLabel, weekdayShort } from '@/lib/calendarDates';
import type { DaySpan } from '@/lib/daySpan';
import { isoWeek, rowWeek } from '@/lib/isoWeek';
import { busyOn, overlapping } from '@/lib/freeBusy';
import type { AllDayItem } from '@/ui/AllDayChip';
import { AllDayRow } from '@/ui/AllDayRow';
import type { CareLineItem } from '@/ui/CareRow';
import type { BandItem } from '@/ui/ContextBand';
import { FamilyBand } from '@/ui/FamilyBand';
import { ContextBlock } from './ContextBlock';
import { groupHandoffs, handoffMarkers } from '@/lib/handoffGroups';
import { EventBlock } from './EventBlock';
import { HandoffMarker } from './HandoffMarker';
import { freeStretch } from './handoffBars';
import { MoreBlock } from './MoreBlock';
import { leadsInto } from '@/lib/travel';
import { TravelLeadIn, TravelLeadOver } from './TravelLeadIn';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { DAY_OPENS, earlierOn, layoutDay, SNAP_MINUTES, slotLabel, type Slot } from './layout';
import { useHourFit } from './useHourFit';
import { useToastClearance } from './useToastClearance';
import { gutterHours, zoneShort } from './eventEdit';
import { allDayItem, contextBand, lookOf, type Looks } from './looks';
import { partOn, snapMinutes, withPreview } from './moveMath';
import { ScopePopover } from './ScopePopover';
import { useBlockEdit } from './useBlockEdit';
import { useDayDrag } from './useDayDrag';
import { STICKY_MATERIAL, usePhoneUnder } from '@/ui/usePhoneSticky';

export interface TimeGridProps {
  days: readonly string[];
  instances: readonly Instance[];
  /** The objects of the instances, calendars and the household's zone: what moving and resizing a block needs to write. */
  objects: readonly CalObject[];
  collections: readonly CalCollection[];
  tz: string;
  meals: readonly Meal[];
  birthdays: readonly Birthday[];
  /** The public holidays shown (quiet chips like birthdays). */
  holidays?: readonly Holiday[];
  people: readonly Person[];
  today: { date: string; minutes: number };
  selectedKey: string | null;
  canEditMeals: boolean;
  slot: Slot | null;
  onSlot: (slot: Slot | null) => void;
  onOpen: (key: string) => void;
  /** The right-click menu of an event (useEventMenus). */
  menuFor?: (instance: Instance) => ContextMenuItem[];
  /** A plain click on an empty column (no drag): the page deselects the event. */
  onEmpty: () => void;
  onDayOpen: (day: string) => void;
  /** A press on an empty column: the day Paste lands on when no slot is held. */
  /** An empty spot of a column was pressed: its day and the minute it snapped to. */
  onDayFocus?: (day: string, from: number) => void;
  /** The spot last pressed, marked on its column while it is the place a paste lands. */
  spot?: { day: string; from: number } | null | undefined;
  onMeal: (date: string, meal: Meal | undefined) => void;
  /** How each instance is drawn (kind and car clash); every instance is yours without it. */
  looks?: Looks;
  /** Every instance of the window, whatever the toggles show, for the busy time shaded while a block is carried. */
  planning?: readonly Instance[];
  /** More context bands for the all-day row, per day (helpers who are away). */
  bands?: ReadonlyMap<string, readonly BandItem[]>;
  /** The Care row's lines per day (one per child); the row is left out when there are none. */
  careLines?: ReadonlyMap<string, readonly CareLineItem[]>;
  /** The children whose rows the Care block may show, in order. */
  careKids?: readonly string[];
  /** Open drop-offs and pick-ups per day that the Show care handoffs switch keeps off the grid (the Family band counts them). */
  openHandoffs?: ReadonlyMap<string, number>;
  /** The days of an all-day quick add being written (the ghost in the all-day row). */
  daySlot?: DaySpan | null;
  /** The all-day row chose its days, or (null) a new press cleared them. */
  onDaySlot?: (span: DaySpan | null) => void;
  /** Sliding days (useSlideSwipe): `visible` days fill the width and the others wait either side, `offset` of them to the left, for a swipe to slide in (styles/slide-days.css). The phone's three days (PhoneThreeDay) give `stickyTop`: the rows stick there, the gutter is narrower, and the Family band and a second zone are left out (the phone's day list has the dinner). The tablet's week (WeekSlide) gives none and keeps the week's look. */
  slide?: { visible: number; offset: number; stickyTop?: string };
}

const SNAP = SNAP_MINUTES;
const snap = (minutes: number) => Math.min(1440, Math.max(0, snapMinutes(minutes)));
const NO_HOLIDAYS: readonly Holiday[] = [];
const HOURS = Array.from({ length: 24 }, (_, h) => h);
const GUTTER_PX = 52;
/** The phone's gutter: room for "07:00" in the plain figures and "All day" on two lines, no more (the grid runs edge to edge). */
const PHONE_GUTTER_PX = 36;
/** The second time zone's hours sit beside the first, wide enough for "15:00 +1". */
const SECOND_GUTTER_PX = 72;
const longDay = (day: string) => longDayLabel(day);

function holidayItems(day: string, holidays: readonly Holiday[]): AllDayItem[] {
  return holidaysOn(day, holidays).map((h) => ({ key: `holiday-${h.date}-${h.name}`, label: h.name, note: h.note }));
}

function birthdayItems(day: string, birthdays: readonly Birthday[]): AllDayItem[] {
  return birthdays.filter((b) => b.date === day).map((b) => ({ key: `bday-${b.card}`, label: `${b.shortName}’s birthday` }));
}

export function TimeGrid({ days, instances: shownInstances, objects, collections, tz, meals, birthdays, holidays = NO_HOLIDAYS, people, today, selectedKey, canEditMeals, slot, onSlot, onOpen, menuFor, onEmpty, onDayOpen, onDayFocus, spot, onMeal, looks, planning, bands, careLines, careKids, openHandoffs, daySlot, onDaySlot, slide }: TimeGridProps) {
  const secondZone = useCalendarPrefs((s) => s.secondZone);
  const phone = slide?.stickyTop !== undefined ? { stickyTop: slide.stickyTop } : null;
  const bandShown = useCalendarStore((s) => s.toggles.band !== false) && !phone;
  const second = secondZone !== '' && days[0] && !phone ? { zone: secondZone, hours: gutterHours(days[0], tz, secondZone), name: zoneShort(days[0], secondZone) } : null;
  const gutterPx = (phone ? PHONE_GUTTER_PX : GUTTER_PX) + (second ? SECOND_GUTTER_PX : 0);
  const columns = slide ? `${gutterPx}px repeat(${days.length}, calc((100% - ${gutterPx}px) / ${slide.visible}))` : `${gutterPx}px repeat(${days.length}, minmax(0, 1fr))`;
  const edit = useBlockEdit({ instances: shownInstances, objects, collections, tz });
  // The block being resized, or waiting for the choice of scope, is drawn at its proposal.
  // An all-day event is moved across the all-day row's days, and its last day changed there.
  const dayDrag = useDayDrag({ instances: shownInstances, objects, collections, tz, axis: 'day' });
  const instances = dayDrag.shown(withPreview(shownInstances, edit.preview));
  const grouped = byDay(instances, days);
  const [drag, setDrag] = useState<Slot | null>(null);
  // The sticky block under the day headers starts where they end, measured because the header wraps with the font.
  const header = useRef<HTMLDivElement>(null);
  const [headerHeight, setHeaderHeight] = useState(50);
  // The day column's width, which decides whether a title needs its second line (blockLines).
  const [columnPx, setColumnPx] = useState<number | undefined>(undefined);
  const across = slide?.visible ?? days.length;
  useLayoutEffect(() => {
    const node = header.current;
    if (!node) return;
    const measure = () => {
      setHeaderHeight(node.offsetHeight || 50);
      const width = (node.clientWidth - gutterPx) / Math.max(1, across);
      // Whole pixels, and only when it changed by a few: a column does not re-render every block for a scrollbar.
      if (width > 0) setColumnPx((was) => (was !== undefined && Math.abs(was - width) < 4 ? was : Math.round(width)));
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [gutterPx, across]);
  const origin = useRef<{ day: string; minutes: number; top: number } | null>(null);
  const hoursRef = useRef<HTMLDivElement>(null);
  const bandRef = useRef<HTMLDivElement>(null);
  // On a phone the day names and the all-day row stick under the period header on the shell's band material (they draw none of their own), so the band is told their height.
  const allDayRef = useRef<HTMLDivElement>(null);
  usePhoneUnder(header, allDayRef, !!phone);
  useToastClearance(bandRef, bandShown);
  const { hourPx: HOUR_PX, atOpening, scrollToMinute } = useHourFit(hoursRef, bandRef);

  const kindOf = (instance: Instance) => lookOf(looks, instance.key).kind;
  const allDay = new Map<string, AllDayItem[]>(
    days.map((day) => [
      day,
      [
        ...(grouped.get(day) ?? []).filter((i) => i.allDay && kindOf(i) !== 'context').map((i) => ({ ...allDayItem(i, lookOf(looks, i.key), people, () => onOpen(i.key), menuFor ? () => menuFor(i) : undefined), edit: dayDrag.chipOf(i, day) })),
        ...holidayItems(day, holidays),
        ...birthdayItems(day, birthdays),
      ],
    ]),
  );
  const allDayBands = new Map<string, BandItem[]>(
    days.map((day) => [day, [...(grouped.get(day) ?? []).filter((i) => i.allDay && kindOf(i) === 'context').map(contextBand), ...(bands?.get(day) ?? [])]]),
  );
  const moving = busyWhileMoving(edit.slot, instances, planning ?? instances, collections, people);

  const minutesAt = (event: ReactPointerEvent<HTMLElement>, top: number) => snap(((event.clientY - top) / HOUR_PX) * 60);

  const down = (event: ReactPointerEvent<HTMLDivElement>, day: string) => {
    // Only the empty column starts a slot, and only with a mouse or pen: a finger scrolls.
    if (event.button !== 0 || event.target !== event.currentTarget || event.pointerType === 'touch') return;
    const top = event.currentTarget.getBoundingClientRect().top;
    const from = Math.min(minutesAt(event, top), 1440 - SNAP);
    origin.current = { day, minutes: from, top };
    onDayFocus?.(day, from);
    event.currentTarget.setPointerCapture(event.pointerId);
    onSlot(null);
    setDrag({ day, from, to: from + SNAP });
  };
  const move = (event: ReactPointerEvent<HTMLDivElement>) => {
    const start = origin.current;
    if (!start) return;
    const here = minutesAt(event, start.top);
    setDrag({ day: start.day, from: Math.min(start.minutes, here), to: Math.max(start.minutes + SNAP, here, Math.min(start.minutes, here) + SNAP) });
  };
  const up = () => {
    const finished = drag;
    origin.current = null;
    setDrag(null);
    // A click without a drag makes no slot (the slot has to be pulled out) and deselects the event instead.
    if (finished && finished.to - finished.from > SNAP) onSlot(finished);
    else if (finished) onEmpty();
  };

  // Care handoffs are bars across the whole column, over the events; the events keep the column's width.
  const columns_ = days.map((day) => {
    const { rest, groups } = groupHandoffs(grouped.get(day) ?? [], day, people);
    const { markers, others } = handoffMarkers(rest, groups, day, people, (i) => lookOf(looks, i.key).kind === 'open');
    const placed = layoutDay(others, day, columnPx);
    const earlier = earlierOn(placed.filter((p) => lookOf(looks, p.instance.key).kind !== 'context').map((p) => p.instance), day);
    return { markers, placed, earlier };
  });
  // The earlier events are said once, in the hours gutter, for the days on screen; a column only marks the day that has some.
  const onScreen = slide ? columns_.slice(slide.offset, slide.offset + slide.visible) : columns_;
  const earlierAll = onScreen.reduce((all, c) => ({ count: all.count + c.earlier.count, first: Math.min(all.first, c.earlier.first) }), { count: 0, first: DAY_OPENS });

  const ghost = drag ?? slot;
  // A week is numbered by most of its days (its Monday's ISO week when it starts on Sunday); a day by its own.
  const firstShown = days[slide?.offset ?? 0] ?? days[0];
  const weekNumber = firstShown ? (across >= 7 ? rowWeek(firstShown) : isoWeek(firstShown)) : 0;

  return (
    <div className={slide ? '' : 'px-[22px]'}>
      <div ref={header} data-days-row="" className={`sticky grid ${phone ? 'z-[15] pt-2' : `top-0 z-20 pt-3.5 ${STICKY_MATERIAL}`}`} style={{ gridTemplateColumns: columns, ...(phone ? { top: phone.stickyTop } : {}) }}>
        {days[0] ? (
          <span className={`flex items-end justify-between self-end pb-3 ${phone ? 'pl-1.5' : 'pl-1'} text-[11px] font-semibold tabular-nums text-[var(--ink-2)]`}>
            <span aria-label={`Week ${weekNumber}`} title={`Week ${weekNumber}`}>
              W{weekNumber}
            </span>
            {second ? (
              <button
                type="button"
                data-testid="second-zone-name"
                title={`${second.zone}: change or remove`}
                aria-label={`Second time zone ${second.name}: change or remove`}
                onClick={() => useCalendarPrefs.getState().setZonePicker('gutter')}
                className="mr-2 rounded px-0.5 text-[11px] font-semibold text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
              >
                {second.name}
              </button>
            ) : null}
          </span>
        ) : (
          <span />
        )}
        {days.map((day) => {
          const isToday = day === today.date;
          return (
            <button
              key={day}
              type="button"
              onClick={() => onDayOpen(day)}
              aria-current={isToday ? 'date' : undefined}
              className={`flex outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${phone ? 'min-h-[44px] flex-col items-center justify-center pb-1.5' : 'items-baseline gap-[7px] px-2 pb-2.5 text-left'} ${isToday ? 'text-[var(--coral-ink)]' : 'text-[var(--ink)]'}`}
            >
              <span aria-hidden="true" className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[inherit]" style={isToday ? undefined : { color: 'var(--ink-2)' }}>
                {weekdayShort(day)}
              </span>
              <span aria-hidden="true" className={`text-[20px] tabular-nums ${isToday ? 'font-bold' : 'font-[650]'}`}>{dayOfMonth(day)}</span>
              <span className="sr-only">{longDay(day)}, open the day</span>
            </button>
          );
        })}
      </div>
      <div ref={allDayRef} className={`sticky ${phone ? 'z-[15]' : `z-20 shadow-[0_1px_0_var(--line)] ${STICKY_MATERIAL}`}`} style={{ top: phone ? `calc(${phone.stickyTop} + ${headerHeight}px)` : headerHeight }}>
        <AllDayRow inset={!!phone} days={days} items={allDay} bands={allDayBands} columns={columns} ghost={daySlot} onPick={onDaySlot} drop={dayDrag} resizeGhost={dayDrag.resizeGhost} />
      </div>

      <div ref={hoursRef} data-days-row="" role="group" aria-label="Hours" onDragLeave={edit.onGridLeave} className="relative grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }} data-testid="hours">
        <div className="relative" style={{ height: 24 * HOUR_PX }}>
          {earlierAll.count > 0 && atOpening ? (
            <button
              type="button"
              data-testid="earlier-hint"
              aria-label={`${earlierAll.count} earlier this ${across > 1 ? 'week' : 'day'}: scroll up to the first`}
              onClick={() => scrollToMinute(earlierAll.first)}
              className="absolute -left-0.5 z-20 flex h-[18px] cursor-pointer items-center whitespace-nowrap rounded-full px-1 text-[10.5px] font-semibold tabular-nums leading-none tracking-tight text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
              style={{ top: (DAY_OPENS / 60) * HOUR_PX + 20 }}
            >
              ↑ {earlierAll.count} earlier
            </button>
          ) : null}
          <span aria-hidden="true" className="contents">
          {HOURS.map((h) => (
            <span key={h} className={`absolute text-[11px] text-[var(--ink-2)] ${phone ? 'left-1.5 tabular-nums' : 'left-0 font-mono'}`} style={{ top: h * HOUR_PX + 3 }}>
              {String(h).padStart(2, '0')}:00
            </span>
          ))}
          {second
            ? HOURS.map((h) => (
                <span key={`z${h}`} data-testid="second-zone-hour" className="absolute font-mono text-[11px] text-[var(--ink-2)]" style={{ top: h * HOUR_PX + 3, left: GUTTER_PX }}>
                  {second.hours[h]}
                </span>
              ))
            : null}
          </span>
        </div>
        {days.map((day, dayIndex) => {
          const { markers, placed, earlier } = columns_[dayIndex] ?? { markers: [], placed: [], earlier: { count: 0, first: DAY_OPENS } };
          const isGhostDay = ghost?.day === day;
          const slotPart = edit.slot ? partOn(edit.slot, day) : null;
          return (
            <div
              key={day}
              role="group"
              aria-label={longDay(day)}
              data-day={day}
              onPointerDown={(event) => down(event, day)}
              onPointerMove={move}
              onPointerUp={up}
              onPointerCancel={up}
              {...edit.columnProps(day)}
              className="relative cursor-crosshair touch-pan-y select-none border-l border-[var(--line)]"
              style={{ height: 24 * HOUR_PX, backgroundImage: `repeating-linear-gradient(to bottom, transparent 0 ${HOUR_PX - 1}px, var(--line) ${HOUR_PX - 1}px ${HOUR_PX}px)` }}
            >
              {moving?.day === day
                ? moving.stretches.map((stretch) => (
                    <div key={stretch.key} data-testid="busy-shade" aria-hidden="true" className="pointer-events-none absolute left-0 right-0 bg-[var(--hue-gray-mark)]" style={{ top: (stretch.from / 60) * HOUR_PX, height: ((stretch.to - stretch.from) / 60) * HOUR_PX }} />
                  ))
                : null}
              {earlier.count > 0 && atOpening ? (
                <button
                  type="button"
                  data-testid="earlier-dot"
                  title={`${earlier.count} earlier`}
                  aria-label={`${earlier.count} earlier in this column: scroll up to the first`}
                  onPointerDown={(event) => event.stopPropagation()}
                  onClick={() => scrollToMinute(earlier.first)}
                  className="absolute right-1 z-20 flex h-[16px] w-[16px] cursor-pointer items-center justify-center rounded-full text-[10px] leading-none text-[var(--ink-2)] opacity-70 outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] hover:opacity-100 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                  style={{ top: (DAY_OPENS / 60) * HOUR_PX + 2 }}
                >
                  ↑
                </button>
              ) : null}
              {placed.map((p) => {
                const look = lookOf(looks, p.instance.key);
                if (p.more) return <MoreBlock key={`more-${p.instance.key}`} placed={p} onOpen={onOpen} />;
                return look.kind === 'context' ? (
                  <ContextBlock key={p.instance.key} placed={p} />
                ) : (
                    <Fragment key={p.instance.key}>
                    <TravelLeadIn placed={p} open={look.kind === 'open'} />
                    <EventBlock day={day} columnPx={columnPx} placed={p} people={people} free={markers.length > 0 ? freeStretch(markers, p.top, p.height) : undefined} selected={p.instance.key === selectedKey} onOpen={onOpen} edit={edit.editOf(p.instance, day)} open={look.kind === 'open'} clash={look.clash} menu={menuFor ? () => menuFor(p.instance) : undefined} />
                  </Fragment>
                );
              })}
              {markers.map((marker) => (
                <HandoffMarker key={marker.key} marker={marker} onOpen={onOpen} menu={menuFor && marker.members.length === 1 && marker.members[0] ? (() => menuFor(marker.members[0] as Instance)) : undefined} selected={marker.members.some((m) => m.key === selectedKey)} edit={marker.members.length === 1 && marker.members[0] ? edit.editOf(marker.members[0], day) : undefined} />
              ))}
              {leadsInto(shownInstances, day).map((instance) => (
                <TravelLeadOver key={`over-${instance.key}`} instance={instance} open={lookOf(looks, instance.key).kind === 'open'} />
              ))}
              {day === today.date ? (
                <div aria-hidden="true" data-testid="now-line" className="pointer-events-none absolute -left-[5px] right-0 z-10 h-0.5 bg-[var(--coral)]" style={{ top: (today.minutes / 60) * HOUR_PX }}>
                  <span className="absolute left-0 top-[-4px] h-2.5 w-2.5 rounded-full bg-[var(--coral)]" />
                </div>
              ) : null}
              {spot && spot.day === day && !ghost ? (
                <div data-testid="paste-spot" aria-hidden="true" className="pointer-events-none absolute left-0 right-0 z-10 border-t-2 border-dashed border-[var(--coral)]" style={{ top: (spot.from / 60) * HOUR_PX }}>
                  <span className="absolute -top-2.5 right-1 rounded bg-[var(--paper)] px-1 text-[11px] font-semibold tabular-nums text-[var(--coral-ink)]">{clockOf(spot.from)}</span>
                </div>
              ) : null}
              {edit.slot && slotPart ? (
                <div
                  data-testid="move-slot"
                  data-from={slotPart.from}
                  aria-hidden="true"
                  className="pointer-events-none absolute left-1 right-1 z-10 flex flex-col gap-0.5 rounded-[10px] border-2 border-dashed border-[var(--coral)] bg-[var(--coral-soft)] px-2 py-[5px]"
                  style={{ top: (slotPart.from / 60) * HOUR_PX, height: ((slotPart.to - slotPart.from) / 60) * HOUR_PX }}
                >
                  <span className="text-xs font-semibold tabular-nums text-[var(--coral-ink)]">{slotLabel(edit.slot)}</span>
                  {moving?.busyNames ? <span className="text-[11.5px] text-[var(--ink)]">{moving.busyNames}</span> : null}
                </div>
              ) : null}
              {isGhostDay && ghost ? (
                <div
                  data-testid="drag-ghost"
                  className="pointer-events-none absolute left-1 right-1 flex flex-col gap-0.5 rounded-[10px] border-2 border-dashed border-[var(--coral)] bg-[var(--coral-soft)] px-2 py-[5px]"
                  style={{ top: (ghost.from / 60) * HOUR_PX, height: ((ghost.to - ghost.from) / 60) * HOUR_PX }}
                >
                  <span className="text-xs font-semibold tabular-nums text-[var(--coral-ink)]">{slotLabel(ghost)}</span>
                  <span className="text-[11.5px] text-[var(--ink-2)]">{durationLabel(ghost.to - ghost.from)}</span>
                </div>
              ) : null}
            </div>
          );
        })}
      </div>

      {edit.ask ? <ScopePopover blockKey={edit.ask.key} onChoose={edit.choose} onCancel={edit.cancel} /> : null}
      {moving && moving.stretches.length > 0 ? (
        // The grey on the day is the busy time of the people the carried event is for; without a word it reads as noise, so the grid says what it is.
        <div role="status" data-testid="busy-legend" className="pointer-events-none fixed bottom-14 left-1/2 z-30 w-fit max-w-[90vw] -translate-x-1/2 truncate rounded-full border border-[var(--line)] bg-[var(--paper)] px-3 py-1 text-[12.5px] text-[var(--ink-2)] shadow-[var(--shadow-float)]">
          Grey is {moving.shadeNames}'s busy time
        </div>
      ) : null}
      {dayDrag.ask ? <ScopePopover blockKey={dayDrag.ask} onChoose={dayDrag.choose} onCancel={dayDrag.cancel} /> : null}

      {/* The day's context is pinned under the hours: one Family band (care and dinner), collapsed to a line unless the person opened it. */}
      {bandShown ? (
        <div ref={bandRef} className={`sticky bottom-0 z-20 ${STICKY_MATERIAL}`}>
          <FamilyBand days={days} columns={columns} people={people} meals={meals} canEditMeals={canEditMeals} onMeal={onMeal} careLines={careLines} careKids={careKids} openHandoffs={openHandoffs} />
        </div>
      ) : null}
    </div>
  );
}

/**
 * The busy time of a carried block's people on the day it is over: the stretches to shade, and who is busy
 * where it would land ("Mila is busy then"). The people are those it is for, else the one person whose lane it is in.
 */
function busyWhileMoving(slot: { key: string; day: string; from: number; to: number } | null, shown: readonly Instance[], planning: readonly Instance[], collections: readonly CalCollection[], people: readonly Person[]) {
  if (!slot) return null;
  const carried = shown.find((instance) => instance.key === slot.key);
  if (!carried) return null;
  const who = carried.for.length > 0 ? carried.for : carried.lanes.length === 1 ? carried.lanes : [];
  const busy = who.map((person) => ({ person, stretches: busyOn(planning, collections, person, slot.day, carried.key) }));
  const names = busy.filter((b) => overlapping(b.stretches, slot.from, slot.to).length > 0).flatMap((b) => people.find((person) => person.id === b.person)?.name ?? []);
  return {
    day: slot.day,
    stretches: busy.flatMap((b) => b.stretches.map((stretch) => ({ ...stretch, key: `${b.person}:${stretch.key}` }))),
    shadeNames: busy.filter((b) => b.stretches.length > 0).flatMap((b) => people.find((person) => person.id === b.person)?.name ?? []).join(' and '),
    busyNames: names.length === 0 ? '' : `${names.join(' and ')} ${names.length === 1 ? 'is' : 'are'} busy then`,
  };
}
