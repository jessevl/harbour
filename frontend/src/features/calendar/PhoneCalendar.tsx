/**
 * @file PhoneCalendar.tsx
 * @description The phone's Calendar tab: the week as a strip of seven days (today in coral ink, the chosen day ringed in coral), the chosen day as its all-day events (in their colour, with the dots and the car mark, a long press for the menu), public holidays (with their note) and birthdays, then a list in Today's look (time, title, the place, a 44 px Join icon at the end of a row with a video call, the car icon of an event that needs the car or the clash mark when another needs it then, and a dot per person for an event for several; an open event says "Who?", and context is a quiet row that does not open) and its dinner; "Nothing on this day." only when the day has nothing at all. Previous and next week and Today (which also chooses today again) sit above the strip; New event (the tab bar's create button) opens a sheet (PhoneNewEvent: title, day, times, all day, For, calendar). An event opens in the details sheet. The status line closes the page, with "1 pick-up without a person" as a button that opens it on its day, as on the desktop.
 * Used by: the calendar page, below 768 px.
 */
import { Fragment, lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { LineIcon } from '@frameer/icons/LineIcon';
import { ChromeIcon, ContextMenu, useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { EventFields, Instance, Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { byDay, partOnDay } from '@/lib/calendarFilter';
import { drawnId, drawnKey, selectedIn } from '@/sync/engine/replacedIds';
import { addDays, addMonths, clock, clockOf, dayOf, dayOfMonth, longDayLabel, monthTitles, phonePeriodTitle, weekdayShort } from '@/lib/calendarDates';
import { videoLink } from '@/lib/videoLink';
import { useCalendarStore } from '@/stores/calendarStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { PanelContent, useStageCreate } from '@frameer/shell/parts';
import { SwipeRow } from '@/ui/SwipeRow';
import { AllDayChip } from '@/ui/AllDayChip';
import { CarMark } from '@/ui/CarMark';
import { JoinIcon } from '@/ui/VideoJoin';
import { DinnerCell } from '@/ui/DinnerCell';
import { PersonDots } from '@/ui/PersonDots';
import { createEvent } from './actions';
import { addedDay, announceAdded } from './added';
import { PhoneNewEvent } from './PhoneNewEvent';
import { eventSwipes } from './eventSwipe';
import { EventPanel } from './EventPanel';
import { MealEditor } from '@/ui/MealEditor';
import { LoadState } from './LoadState';
import { StatusLine } from './StatusLine';
import { useCalendarData } from './useCalendarData';
import { useEventMenus } from './useEventMenus';
import { useReminders } from './useReminders';
import { allDayItem, contextBand, lookOf, WHO, type Look } from './looks';
import { openHandoffs } from './status';
import { dayShape, groupHandoffs, ownersOf, phoneDay, stripDots, type DayRow } from './phoneDay';
import { PhoneHandoffs } from './PhoneHandoffs';
import { PhoneMonth } from './PhoneMonth';
import { PhoneThreeDay } from './PhoneThreeDay';
import { hueVar } from '@/lib/hue';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { holidayWords } from '@/lib/holidays';
import { ContextBand } from '@/ui/ContextBand';
import { PHONE_STICKY, usePhoneSticky } from '@/ui/usePhoneSticky';

/** The phone's views: the day's list under the week strip, three days of the time grid, the month, the year. */
type PhoneMode = 'day' | 'three' | 'month' | 'year';
const DAY_MODE = { id: 'day', label: 'Day', line: 'day', step: 'week' } as const;
const MODES: ReadonlyArray<{ id: PhoneMode; label: string; line: 'day' | 'threeday' | 'month' | 'calendarrange'; step: string }> = [
  DAY_MODE,
  { id: 'three', label: '3 days', line: 'threeday', step: '3 days' },
  { id: 'month', label: 'Month', line: 'month', step: 'month' },
  { id: 'year', label: 'Year', line: 'calendarrange', step: 'year' },
];

const ROUND = 'flex h-11 w-11 items-center justify-center rounded-full border border-[var(--line-2)] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** The time column of a row on `day`: the start with the end under it, "until" and the end on the last day of an event over several days, "All day" for a whole day. */
function RowTime({ instance, day }: { instance: Instance; day: string }) {
  const part = partOnDay(instance, day);
  if (part === 'one')
    return (
      <span className="flex flex-col leading-tight">
        {clock(instance.start)}
        <span className="text-[12px] opacity-75">{clock(instance.end)}</span>
      </span>
    );
  if (part === 'first') return <>{clock(instance.start)}</>;
  if (part === 'last')
    return (
      <span className="flex flex-col leading-tight">
        <span className="font-sans text-[11.5px]">until</span>
        {clock(instance.end)}
      </span>
    );
  return <>All day</>;
}

/** Who a row is for, as the colour bar and the initials (the initial stands for the colour, so a row never depends on colour alone). */
function Owners({ people }: { people: readonly Person[] }) {
  if (people.length === 0) return null;
  if (people.length === 1 && people[0]) return <PersonAvatar initial={people[0].initial} hue={people[0].hue} size={20} label={people[0].name} />;
  return <PersonDots people={people} size={20} ring="var(--paper)" srText />;
}

/** The slim line between what is over and what is coming. */
function NowLine({ minutes }: { minutes: number }) {
  return (
    <li data-testid="now-line" className="relative flex h-3 items-center px-3">
      <span aria-hidden="true" className="h-2 w-2 flex-shrink-0 rounded-full bg-[var(--coral)]" />
      <span aria-hidden="true" className="h-px flex-1 bg-[var(--coral)]" />
      <span className="sr-only">Now, {clockOf(minutes)}</span>
    </li>
  );
}

function EventRow({ instance, day, people, look, onOpen, menu, past, fresh = false }: { fresh?: boolean; instance: Instance; day: string; people: readonly Person[]; look: Look; onOpen: (key: string) => void; menu?: () => ContextMenuItem[]; past: boolean }) {
  // The long press opens the event's menu as a sheet; a context row has none.
  const context = useContextMenu(() => (look.kind === 'context' ? [] : (menu?.() ?? [])), { label: `Actions for ${instance.summary}` });
  const video = videoLink({ conference: instance.video });
  if (look.kind === 'context') {
    return (
      <li data-kind="context" className="flex items-start gap-3 border-b border-[var(--line)] bg-[var(--paper-3)] px-3 py-2.5 last:border-b-0">
        <span className="w-11 flex-shrink-0 font-mono text-[13px] text-[var(--ink)]">
          <RowTime instance={instance} day={day} />
        </span>
        <span className="min-w-0 flex-1 truncate text-[14px] text-[var(--ink)]">{instance.summary}</span>
      </li>
    );
  }
  return (
    <li data-past={past ? '' : undefined} data-fresh={fresh ? '' : undefined} className={`relative border-b border-[var(--line)] last:border-b-0 ${past ? 'opacity-60' : ''} ${fresh ? 'row-fresh' : ''}`}>
      <span aria-hidden="true" data-testid="owner-bar" className="pointer-events-none absolute bottom-2 left-0 top-2 z-[1] w-1 rounded-r-full" style={{ background: look.kind === 'open' ? 'var(--ink-2)' : hueVar(instance.hue, 'stroke') }} />
      {/* The menu is a sheet on a phone, so Give needs no anchor. */}
      <SwipeRow {...eventSwipes(menu?.() ?? [], () => context.open({ x: 0, y: 0 }, null))}>
      <div className="flex min-w-0 items-start">
      <button type="button" onClick={() => onOpen(instance.key)} {...context.triggerProps} className={`flex min-h-[44px] min-w-0 flex-1 items-start gap-2.5 px-3 py-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)] ${context.isOpen ? 'ring-2 ring-inset ring-[var(--coral-line)]' : ''}`}>
        <span className="w-11 flex-shrink-0 pt-0.5 font-mono text-[13px] text-[var(--ink-2)]">
          <RowTime instance={instance} day={day} />
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="min-w-0 truncate text-[15px] font-semibold text-[var(--ink)]" style={{ flexShrink: 1, minWidth: '4ch' }}>
              {instance.summary}
            </span>
            {look.kind === 'open' ? <span className="flex-shrink-0 text-[13px] font-semibold text-[var(--ink-2)]">{WHO}</span> : null}
            {instance.car ? <CarMark size={16} clash={look.clash} className={look.clash ? '' : 'text-[var(--ink-2)]'} /> : null}
            <Owners people={ownersOf(instance, people)} />
          </span>
          {instance.location ? <span className="mt-0.5 block truncate text-[13px] text-[var(--ink-2)]">{instance.location}</span> : null}
        </span>
      </button>
      {video ? <JoinIcon link={video} size={18} className="mr-1 mt-1 h-11 w-11 text-[var(--ink-2)]" /> : null}
      </div>
      </SwipeRow>
      {context.menu}
    </li>
  );
}

const YearView = lazy(() => import('./YearView').then((m) => ({ default: m.YearView })));

export function PhoneCalendar() {
  const data = useCalendarData();
  const { view, firstDay, toggles, anchor, answer, selectedKey, changedElsewhere, failed } = useCalendarStore(useShallow((s) => ({ view: s.view, firstDay: s.firstDay, toggles: s.toggles, anchor: s.anchor, answer: s.answer, selectedKey: s.selectedKey, changedElsewhere: s.changedElsewhere, failed: s.failed })));
  const store = useCalendarStore.getState();
  const [day, setDay] = useState<string | null>(null);
  const band = useRef<HTMLDivElement>(null);
  usePhoneSticky(band, true);
  const [entryOpen, setEntryOpen] = useState(false);
  // New event is the tab bar's create button (a floating button of its own sat over the day's last rows).
  const openEntry = useCallback(() => setEntryOpen(true), []);
  useStageCreate({ label: 'New event', run: openEntry, open: entryOpen, opensDialog: true });
  // The event just added: its row is lit for a moment on its own day.
  const [fresh, setFresh] = useState<string | null>(null);
  useEffect(() => {
    if (fresh === null) return;
    const timer = window.setTimeout(() => setFresh(null), 2500);
    return () => window.clearTimeout(timer);
  }, [fresh]);
  // The year is a screen of the tab, not a view of the store: the phone keeps its week window underneath.
  const [yearOpen, setYearOpen] = useState(false);
  const [mealEdit, setMealEdit] = useState<{ date: string; meal: Meal | undefined } | null>(null);
  const me = data.me ?? '';
  useReminders(data.tz, data.today.date);
  const menus = useEventMenus({ objects: answer?.objects ?? [], collections: data.collections, people: data.people, me, onOpen: (key) => open(key) });

  // The phone shows its day list (on a week's window), three days or the month; a lanes, agenda or day view chosen on a desktop does not apply here.
  useEffect(() => {
    if (view !== 'week' && view !== 'three' && view !== 'month') store.setView('week');
  }, [view, store]);
  const mode: PhoneMode = yearOpen ? 'year' : view === 'three' ? 'three' : view === 'month' ? 'month' : 'day';
  const current = MODES.find((m) => m.id === mode) ?? DAY_MODE;

  const { day: chosen, allDay, timed, birthdays, holidays, nothing } = phoneDay(data.instances, data.birthdays, data.days, data.today.date, day, anchor, data.holidays);
  // A dot under each day that has events (up to three), so a week can be read at a glance.
  const stripCounts = byDay(data.instances, data.days);
  const shape = dayShape(timed, chosen, data.today.date, data.today.minutes);
  const items = groupHandoffs(shape.rows);
  // The now line goes before the first entry that starts after it (after the last one when all are over).
  const nowItem = shape.nowAt === null ? undefined : items.find((item) => shape.nowAt !== null && shape.nowAt <= item.at);
  const selected = selectedIn(answer?.instances, selectedKey);
  const openOnes = openHandoffs(data.toggled);
  // The lit row comes into view (its day may be long); it appears with the event, a moment after the sheet closes.
  const rowCount = shape.rows.length;
  useEffect(() => {
    if (fresh === null) return;
    document.querySelector('[data-testid="calendar-phone"] li[data-fresh]')?.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }, [fresh, rowCount]);

  const open = (key: string) => {
    store.select(key);
    useNavigationStore.getState().setSidePanelOpen(true);
  };
  /** Another view, on the day being looked at: three days start on it, the month and the year hold it. */
  const choose = (next: PhoneMode) => {
    setYearOpen(next === 'year');
    if (next === 'year') return;
    const want = next === 'three' ? 'three' : next === 'month' ? 'month' : 'week';
    const from = mode === 'three' || mode === 'month' ? anchor : chosen;
    if (view !== want) store.setView(want);
    if (next === 'day') setDay(from);
    store.goTo(from);
  };
  /** A day pressed in the three days or the month: its list. */
  const openDay = (date: string) => {
    setYearOpen(false);
    if (view !== 'week') store.setView('week');
    store.goTo(date);
    setDay(date);
  };
  const title = mode === 'year' ? anchor.slice(0, 4) : !data.loaded && mode !== 'three' ? '' : mode === 'three' ? phonePeriodTitle(anchor, addDays(anchor, 3)) : mode === 'month' ? (monthTitles(anchor)[0] ?? '') : phonePeriodTitle(data.from, data.to);
  const viewItems: ContextMenuItem[] = MODES.map((m) => ({ id: m.id, label: m.label, line: m.line, checked: m.id === mode, onClick: () => choose(m.id) }));
  const saveSheet = async (event: EventFields, calendar: 'family' | 'personal') => {
    const id = await createEvent({ event, collections: data.collections, people: data.people, me, calendar });
    setEntryOpen(false);
    announceAdded(event, id, undefined, data.tz);
    // Show where it went: the view moves to the event's day (and its week), and the new row is lit.
    const day = addedDay(event, data.tz);
    if (day !== '') {
      setYearOpen(false);
      if (!data.days.includes(day)) store.goTo(day);
      setDay(day);
    }
    if (id) setFresh(drawnId(id));
  };

  return (
    <div className="flex min-h-full flex-col pb-[var(--phone-bottom)]" data-testid="calendar-phone">
      {selected ? (
        <PanelContent title="Event" onClose={() => store.select(null)}>
          <EventPanel key={drawnKey(selected)} instance={selected} object={answer?.objects.find((o) => o.id === selected.object)} people={data.people} collection={data.collections.find((c) => c.id === selected.collection)} tz={data.tz} changedElsewhere={changedElsewhere === selected.object} onClose={() => store.select(null)} />
        </PanelContent>
      ) : null}
      {/* The period's header stays under the phone's header in every view, on its material: the three days open at the current hour, which would scroll it away. */}
      <div ref={band} className={`flex items-center gap-1.5 px-3 pb-1 ${PHONE_STICKY}`} data-testid="calendar-period">
        <button type="button" onClick={() => (yearOpen ? store.goTo(addMonths(anchor, -12)) : store.shift(-1))} aria-label={`Previous ${current.step}`} className={ROUND}>
          <ChromeIcon name="chevronLeft" className="h-4 w-4" />
        </button>
        <h2 className="min-w-0 flex-1 truncate text-center text-[15px] font-semibold text-[var(--ink)]">{title}</h2>
        <ContextMenu items={viewItems} trigger="click" label="View" className="inline-flex">
          <button type="button" aria-label={`View: ${current.label}`} aria-haspopup="menu" title="View" className={ROUND}>
            <LineIcon name={current.line} size={20} />
          </button>
        </ContextMenu>
        <button
          type="button"
          onClick={() => {
            // Today chooses today again, not the day picked earlier in the week.
            setDay(null);
            setYearOpen(false);
            store.today();
          }}
          className="h-11 rounded-full border border-[var(--line-2)] px-3.5 text-[13px] font-medium text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Today
        </button>
        <button type="button" onClick={() => (yearOpen ? store.goTo(addMonths(anchor, 12)) : store.shift(1))} aria-label={`Next ${current.step}`} className={ROUND}>
          <ChromeIcon name="chevronLeft" className="h-4 w-4 rotate-180" />
        </button>
      </div>

      {yearOpen ? (
        <Suspense fallback={<LoadState failed={false} />}>
          <YearView
            anchor={anchor}
            today={data.today.date}
            tz={data.tz}
            firstDay={firstDay}
            collections={data.collections}
            toggles={toggles}
            onDay={(date) => {
              store.goTo(date);
              setDay(date);
              setYearOpen(false);
            }}
            onFocusDay={store.goTo}
          />
        </Suspense>
      ) : null}
      {mode === 'three' ? (
        <PhoneThreeDay data={data} anchor={anchor} objects={answer?.objects} selectedKey={selectedKey} onOpen={open} menuFor={menus.menuFor} onDay={openDay} onMove={(by) => store.goTo(addDays(anchor, by))} />
      ) : null}
      {mode === 'month' ? data.loaded ? <PhoneMonth anchor={anchor} instances={data.instances} today={data.today.date} onDay={openDay} /> : <LoadState failed={failed} /> : null}
      {entryOpen ? (
        <PhoneNewEvent day={chosen} today={data.today.date} tz={data.tz} people={data.people} onSave={saveSheet} onClose={() => setEntryOpen(false)} />
      ) : null}
      <div className={mode === 'day' ? 'contents' : 'hidden'}>
      <div role="group" aria-label="Days of the week" className="grid grid-cols-7 gap-0.5 px-3 pb-1.5">
        {data.days.map((date) => {
          const isToday = date === data.today.date;
          const on = date === chosen;
          const busy = stripCounts.get(date)?.length ?? 0;
          const dots = stripDots(stripCounts.get(date) ?? []);
          return (
            <button
              key={date}
              type="button"
              aria-pressed={on}
              aria-current={isToday ? 'date' : undefined}
              onClick={() => setDay(date)}
              className={`flex min-h-[44px] flex-col items-center rounded-2xl py-1.5 outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_1px_var(--coral-line)]' : ''}`}
            >
              <span aria-hidden="true" className="text-[11px] font-semibold uppercase text-[var(--ink-2)]">{weekdayShort(date)}</span>
              <span aria-hidden="true" className={`text-[17px] tabular-nums ${isToday ? 'font-bold text-[var(--coral-ink)]' : 'font-semibold text-[var(--ink)]'}`}>{dayOfMonth(date)}</span>
              <span data-testid="strip-dots" data-count={dots} aria-hidden="true" className="flex h-1.5 items-center gap-[3px]">
                {Array.from({ length: dots }, (_, i) => (
                  <span key={i} className="h-1.5 w-1.5 rounded-full bg-[var(--ink-2)]" />
                ))}
              </span>
              <span className="sr-only">{longDayLabel(date)}{busy > 0 ? `, ${busy} ${busy === 1 ? 'event' : 'events'}` : ''}</span>
            </button>
          );
        })}
      </div>

      <h3 className="px-5 pb-1 pt-1 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{longDayLabel(chosen)}</h3>
      {!data.loaded ? (
        <LoadState failed={failed} />
      ) : (
        <>
          {allDay.length + holidays.length + birthdays.length > 0 ? (
            <ul aria-label="All day" className="mx-3 mb-2 flex flex-wrap gap-1.5">
              {allDay.map((i) => (
                <li key={i.key} data-kind={lookOf(data.looks, i.key).kind}>
                  {lookOf(data.looks, i.key).kind === 'context' ? (
                    <ContextBand band={contextBand(i)} className="!w-auto rounded-lg py-1 text-[13px]" />
                  ) : (
                    <AllDayChip item={allDayItem(i, lookOf(data.looks, i.key), data.people, () => open(i.key), () => menus.menuFor(i))} className="min-h-[32px] px-2.5 text-[13px]" />
                  )}
                </li>
              ))}
              {holidays.map((h) => (
                <li key={`${h.date}-${h.name}`} className="rounded-lg bg-[var(--paper-3)] px-2.5 py-1 text-[13px] text-[var(--ink)]">{holidayWords(h)}</li>
              ))}
              {birthdays.map((b) => (
                <li key={b.card} className="rounded-lg bg-[var(--paper-3)] px-2.5 py-1 text-[13px] text-[var(--ink)]">{b.shortName}’s birthday</li>
              ))}
            </ul>
          ) : null}
          <ul aria-label="Events" className="mx-3 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
            {nothing ? <li className="px-3 py-4 text-sm text-[var(--ink-2)]">Nothing on this day.</li> : null}
            {items.map((item) => {
              const line = item === nowItem;
              const single = (row: DayRow) => (
                <EventRow key={`${drawnId(row.instance.object)}/${row.instance.recurrenceId ?? ''}`} instance={row.instance} day={chosen} people={data.people} look={lookOf(data.looks, row.instance.key)} onOpen={open} menu={() => menus.menuFor(row.instance)} past={row.past} fresh={fresh !== null && (drawnId(row.instance.object) === fresh || row.instance.object === fresh)} />
              );
              return (
                <Fragment key={item.kind === 'row' ? `${drawnId(item.row.instance.object)}/${item.row.instance.recurrenceId ?? ''}` : item.handoff}>
                  {line ? <NowLine minutes={data.today.minutes} /> : null}
                  {item.kind === 'row' ? single(item.row) : <PhoneHandoffs handoff={item.handoff} rows={item.rows} people={data.people} renderRow={single} />}
                </Fragment>
              );
            })}
            {!nowItem && shape.nowAt !== null && shape.rows.length > 0 ? <NowLine minutes={data.today.minutes} /> : null}
            <li className="min-h-[44px] border-t border-[var(--line)] px-3 py-3">
              <div className="flex items-start gap-2.5">
                <span className="w-11 flex-shrink-0 pt-1 font-mono text-[13px] text-[var(--ink-2)]">Dinner</span>
                <div className="min-w-0 flex-1">
                  <DinnerCell date={chosen} meal={data.meals.find((m) => m.date === chosen)} people={data.people} canEdit={data.canEditMeals} onEdit={(date, meal) => setMealEdit({ date, meal })} meals={data.meals} />
                </div>
              </div>
            </li>
          </ul>
        </>
      )}
      {data.status ? (
        <StatusLine
          status={data.status}
          open={
            openOnes
              ? {
                  text: openOnes.text,
                  onGo: () => {
                    const first = data.toggled.find((i) => i.key === openOnes.first);
                    if (first) setDay(dayOf(first.start));
                    open(openOnes.first);
                  },
                }
              : null
          }
          className="mt-3 !px-5"
        />
      ) : null}
      </div>
      {mealEdit ? <MealEditor date={mealEdit.date} meal={mealEdit.meal} people={data.people} onClose={() => setMealEdit(null)} /> : null}
    </div>
  );
}
