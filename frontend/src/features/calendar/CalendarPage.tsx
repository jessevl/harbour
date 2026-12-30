/**
 * @file CalendarPage.tsx
 * @description The calendar on the stage (`/calendar`): Day, Week, Month, Lanes and Agenda of the household, the status line under them ("23 events · 6 of 7 dinners planned · 1 pick-up without a person"), the typed New event card, the drag popover, the dinner editor, and the event in the side panel. The care week is in it: the Care row of Week and Day and the care line in the children's lanes (useCareBands), and a band's care day in the side panel (CareDaySide). Its controls sit in the docked bar. On a phone the Calendar tab (PhoneCalendar) takes over. The page starts the calendar store for the household's zone and people and stops it when it closes; `?date&event` opens an event (useCalendarSearch).
 * Used by: the `/calendar` route, as a lazy chunk.
 */
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { useIsMobile } from '@frameer/shell/useShellMode';
import type { EventFields, Instance, Meal } from '@/api/davTypes';
import { clock, dayOf, daysBetween, longDayLabel, monthTitles, periodTitles, weekStart } from '@/lib/calendarDates';
import { useContactsStore } from '@/stores/contactsStore';
import { spanBetween, type DaySpan } from '@/lib/daySpan';
import { PanelContent, STAGE_SCROLL, stageScroll, useStageTools } from '@frameer/shell/parts';
import { useAuthStore } from '@/stores/authStore';
import { useCalendarStore, type CalendarView, type EventDraft } from '@/stores/calendarStore';
import { useFirstDay, useHouseholdStore } from '@/stores/householdStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { useShortcut } from '@/lib/shortcuts';
import { undoLast } from '@/lib/undoLast';
import { nextViewMode, viewMode } from '@/lib/calendarFilter';
import type { BandItem } from '@/ui/ContextBand';
import { useOthers } from './useOthers';
import { announceAdded } from './added';
import { CareDaySide, type HandoffLink } from '@/ui/care/CareDaySide';
import { ChipEntry, type EntrySubmit } from '@/ui/ChipEntry';
import { AgendaView } from './AgendaView';
import { DragPopover } from './DragPopover';
import { EntryPanelNote } from './EntryPanelNote';
import type { EditScope } from './eventEdit';
import { EventCard } from './EventCard';
import { GuestChangePrompt } from './GuestChangePrompt';
import { EventPanel } from './EventPanel';
import { usePanelSide } from './panelSide';
import { LanesView } from './LanesView';
import { useEventMenus } from './useEventMenus';
import { LoadState } from './LoadState';
import { MealForm } from '@/ui/MealEditor';
import { MealMoveContext } from '@/ui/mealMoveContext';
import { MoveMealForm } from '@/ui/MoveMealForm';
import type { CareForm } from '@/stores/careFormStore';
import { SickForm } from '@/ui/care/SickForm';
import { SwapForm } from '@/ui/care/SwapForm';
import { MonthView } from './MonthView';
import { NewEventPanel } from './NewEventPanel';
import { PhoneCalendar } from './PhoneCalendar';
import { StatusLine } from './StatusLine';
import { WorkEmpty } from './WorkEmpty';
import { WeekSlide } from './WeekSlide';

const YearView = lazy(() => import('./YearView').then((m) => ({ default: m.YearView })));
import { createEvent } from './actions';
import { calendarOf, defaultCalendar } from '@/lib/calendarDefault';
import { eventFromParse, whenContext } from './entry';
import type { Slot } from './layout';
import { copyEvent, pasteEvent } from './paste';
import { openHandoffs } from './status';
import { useCalendarData } from './useCalendarData';
import { useCareBands } from './useCareBands';
import { useCalendarSearch } from './useCalendarSearch';
import { useCalendarTools } from './useCalendarTools';
import { printLabel } from '@/lib/printSheet';
import { PrintSheet, type PrintMode } from './PrintSheet';
import { useReminders } from './useReminders';
import { drawnKey, selectedIn } from '@/sync/engine/replacedIds';

const NO_BANDS: ReadonlyMap<string, readonly BandItem[]> = new Map();
const PERIOD: Record<CalendarView, string> = { day: 'day', week: 'week', month: 'month', lanes: 'week', agenda: '28 days', year: 'year', three: '3 days' };
/** How the Work view's empty line says the window it is empty for. */
const WHEN: Record<CalendarView, string> = { day: 'on this day', week: 'this week', month: 'this month', lanes: 'this week', agenda: 'in the next 28 days', year: 'this year', three: 'in these days' };

/** The day's drop-off and pick-up events of a care block's child, as the care day links to them. */
function handoffLinks(instances: readonly Instance[], block: string, people: readonly { id: string; name: string }[]): HandoffLink[] {
  const date = block.slice(0, 10);
  const child = block.split('/')[1] ?? '';
  return instances
    .filter((i) => i.handoff && i.status !== 'cancelled' && dayOf(i.start) === date && (i.plan?.children.includes(child) ?? false))
    .sort((a, b) => a.start.localeCompare(b.start))
    .map((i) => {
      const who = i.for.length > 0 ? i.for.map((id) => people.find((p) => p.id === id)?.name ?? '').join(', ') : 'Who?';
      return { key: i.key, label: `${i.summary} · ${clock(i.start)} · ${who}` };
    });
}

function Desktop() {
  const data = useCalendarData();
  // Only what the page draws: the loading flags change with every step and are not among them.
  const { view, anchor, answer, selectedKey, draft, changedElsewhere, failed, toggles } = useCalendarStore(useShallow((s) => ({ view: s.view, anchor: s.anchor, answer: s.answer, selectedKey: s.selectedKey, draft: s.draft, changedElsewhere: s.changedElsewhere, failed: s.failed, toggles: s.toggles })));
  const store = useCalendarStore.getState();
  const firstDay = useCalendarStore((s) => s.firstDay);
  // The three days are the phone's: a desktop opened after them shows the week.
  useEffect(() => {
    if (view === 'three') store.setView('week');
  }, [view, store]);
  const [entryOpen, setEntryOpen] = useState(false);
  const [slot, setSlot] = useState<Slot | null>(null);
  const [daySlot, setDaySlot] = useState<DaySpan | null>(null);
  const [mealEdit, setMealEdit] = useState<{ date: string; meal: Meal | undefined } | null>(null);
  const [careBlock, setCareBlock] = useState<string | null>(null);
  // The week or month being printed: the sheet is up only while the print dialog is.
  const [printing, setPrinting] = useState<PrintMode | null>(null);
  // "Move to another day…" of a dinner is a form above whatever the panel shows (the panel stack of this page); choosing another thing in the panel leaves it (the form belongs to the panel's content at `over`).
  const [moveOpen, setMoveOpen] = useState<{ meal: Meal; over: string } | null>(null);
  const over = [selectedKey ?? '', draft ? 'draft' : '', careBlock ?? '', mealEdit?.date ?? ''].join('|');
  const moving = moveOpen?.over === over ? moveOpen.meal : null;
  // Swap this day and Call in sick of the care day are forms of this panel too, under the same rule.
  const [careFormOpen, setCareFormOpen] = useState<{ form: Extract<CareForm, { kind: 'swap' | 'sick' }>; over: string } | null>(null);
  const careForm = careFormOpen?.over === over ? careFormOpen.form : null;
  const openCareForm = useCallback((form: Extract<CareForm, { kind: 'swap' | 'sick' }>) => {
    // The form lives in the side panel: a closed panel opens for it (the menu's Swap and Move showed nothing while it was closed).
    useNavigationStore.getState().setSidePanelOpen(true);
    setCareFormOpen({ form, over });
  }, [over]);
  const openMove = useCallback((meal: Meal) => {
    useNavigationStore.getState().setSidePanelOpen(true);
    setMoveOpen({ meal, over });
  }, [over]);
  const scroller = useRef<HTMLDivElement>(null);
  // The selected event is shown in a card (a click on its block in the day or week grid on a desktop); the card grows into the sheet with "More options", which clears this. It follows the selection, not the key: a change of the event's time can give it another key.
  const [card, setCard] = useState(false);
  const [grown, setGrown] = useState(false);
  const [grownScope, setGrownScope] = useState<EditScope | undefined>(undefined);
  // Nothing selected: the card and the grown sheet are over (set while rendering, as React advises for state that follows a value).
  const [cardSeen, setCardSeen] = useState(selectedKey);
  if (cardSeen !== selectedKey) {
    setCardSeen(selectedKey);
    if (!selectedKey) {
      setCard(false);
      setGrown(false);
    }
  }
  const me = data.me ?? '';
  const cards = useContactsStore((s) => s.cards);
  const contacts = useMemo(() => cards.filter((c) => c.kind === 'individual' && (c.emails?.length ?? 0) > 0).map((c) => ({ name: c.name.full, email: c.emails?.[0]?.value ?? '' })), [cards]);
  // "wed 14:00" is read in the week on screen when that is not this week.
  const viewStart = view === 'day' || view === 'week' || view === 'lanes' ? weekStart(anchor, firstDay) : '';
  const ctx = useMemo(() => whenContext(data.people, me, data.tz, [], contacts, viewStart), [data.people, me, data.tz, contacts, viewStart, entryOpen]); // eslint-disable-line react-hooks/exhaustive-deps -- `now` is read when the card opens
  useReminders(data.tz, data.today.date);

  // The hours open at 07:30, or half an hour above the first event when that is earlier; the rest is a scroll away. The New event card sits above them, so it brings the top into view.
  useEffect(() => {
    if (!data.loaded) return;
    // The New event line floats over the grid, so opening it never moves the hours.
    // The time grid opens itself at 07:00 (useHourFit); the other views start at the top.
    if (view !== 'day' && view !== 'week') scroller.current?.scrollTo({ top: 0 });
  }, [view, data.loaded, data.from]);

  const openNew = useCallback(() => setEntryOpen(true), []);
  // The tools are registered with the bar: stable callbacks, or the registration would restart on every render.
  const onPrev = useCallback(() => useCalendarStore.getState().shift(-1), []);
  const onNext = useCallback(() => useCalendarStore.getState().shift(1), []);
  useShortcut('calendar.new', openNew);
  useShortcut('calendar.today', store.today);
  useShortcut('calendar.undo', undoLast);
  useShortcut('calendar.undoMod', undoLast);
  const others = useOthers();
  useShortcut('calendar.mode', () => store.setViewMode(nextViewMode(viewMode(toggles, others)), others));
  useShortcut('calendar.prev', onPrev);
  useShortcut('calendar.next', onNext);
  // Copy and Paste: the event selected is kept, and a copy lands on the held slot, the selected day, the last empty column pressed or the day the view is on.
  const [pressed, setFocus] = useState<{ day: string; from: number } | null>(null);
  // The last empty slot pressed is the paste target until an event is selected after it (then that event's day is): one source for the shortcut and the grid's handler.
  const focus = pressed;
  const [seenKey, setSeenKey] = useState(selectedKey);
  if (seenKey !== selectedKey) {
    setSeenKey(selectedKey);
    if (selectedKey) setFocus(null);
  }
  const focusDay = focus?.day ?? null;
  // The paste-target marker never outlives its moment: Escape, another view, another period or a new event clears it.
  const [seenView, setSeenView] = useState(`${view}|${anchor}`);
  if (seenView !== `${view}|${anchor}`) {
    setSeenView(`${view}|${anchor}`);
    setFocus(null);
  }
  useEffect(() => {
    if (!focus) return;
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === 'Escape') setFocus(null);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [focus]);
  const picked = selectedIn(data.toggled, selectedKey);
  const copyPicked = useCallback(() => {
    if (picked) copyEvent(picked);
  }, [picked]);
  // One paste per key press: the registry and the grid's own handler (blocks keep the focus after a click) can both hear the same key.
  const pastedAt = useRef(0);
  const pasteHere = useCallback(() => {
    if (Date.now() - pastedAt.current < 120) return;
    pastedAt.current = Date.now();
    const role = data.people.find((p) => p.id === data.me)?.role;
    void pasteEvent(role, data.collections, { slot, selectedDay: focus ? null : picked ? dayOf(picked.start) : null, focusDay, focusFrom: focus?.from ?? null, days: data.days, anchor });
    setFocus(null);
  }, [data.people, data.me, data.collections, data.days, anchor, slot, picked, focus, focusDay]);
  useShortcut('calendar.copy', picked ? copyPicked : null);
  useShortcut('calendar.paste', pasteHere);
  // The shortcut registry stays quiet while a block has the focus (blocks own their keys), and a click leaves the focus on the block: Copy and Paste are answered here for that case only.
  const onBlockChord = useCallback(
    (event: KeyboardEvent<HTMLElement>) => {
      if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey || !(event.target instanceof HTMLElement) || !event.target.closest('[data-key]')) return;
      if (event.key === 'c' && picked && !window.getSelection()?.toString()) {
        event.preventDefault();
        copyPicked();
      } else if (event.key === 'v') {
        event.preventDefault();
        pasteHere();
      }
    },
    [picked, copyPicked, pasteHere],
  );
  const printable: PrintMode | null = printLabel(view) === null ? null : view === 'week' || view === 'lanes' ? 'week' : 'month';
  const titles = useMemo(() => (data.loaded ? (view === 'year' ? [anchor.slice(0, 4)] : view === 'month' ? monthTitles(anchor) : periodTitles(data.from, data.to)) : ['']), [data.loaded, view, anchor, data.from, data.to]);
  // A stable print handler: a new function each draw made the stage tools change every draw, which looped.
  const onPrint = useMemo(() => (printable ? () => setPrinting(printable) : undefined), [printable]);
  const tools = useCalendarTools({
    view,
    period: PERIOD[view],
    titles,
    onView: store.setView,
    onPrev,
    onNext,
    onToday: store.today,
    onNew: openNew,
    onPrint,
  });
  useStageTools(tools);

  const showPanel = useCallback(() => useNavigationStore.getState().setSidePanelOpen(true), []);
  // An event with a block in the grid on a desktop opens in a card beside the block; anywhere else (Month, Lanes, Agenda, a phone, a link to an event) it opens in the sheet.
  const showEvent = useCallback(
    (key: string) => {
      const block = window.innerWidth >= 768 ? document.querySelector(`[data-testid="event-block"][data-key="${CSS.escape(key)}"]`) : null;
      setCard(block !== null);
      setGrown(false);
      if (block) useNavigationStore.getState().setSidePanelOpen(false);
      else showPanel();
    },
    [showPanel],
  );
  // Choosing the selected event again deselects it; the panel stays open and shows what it is for.
  const open = useCallback(
    (key: string) => {
      setCareBlock(null);
      setMealEdit(null);
      const chosen = useCalendarStore.getState().selectedKey;
      store.select(key === chosen ? null : key);
      if (key !== chosen) showEvent(key);
    },
    [store, showEvent],
  );
  const deselect = useCallback(() => useCalendarStore.getState().select(null), []);
  // The menus' Open always opens (a click on the open event deselects it).
  const openFromMenu = useCallback(
    (key: string) => {
      setCareBlock(null);
      setMealEdit(null);
      useCalendarStore.getState().select(key);
      showEvent(key);
    },
    [showEvent],
  );
  const menus = useEventMenus({ objects: answer?.objects ?? [], collections: data.collections, people: data.people, me, onOpen: openFromMenu });

  // A care band opens its day in the side panel; an event or a new one chosen after it takes the panel back.
  const openBlock = useCallback(
    (block: string) => {
      useCalendarStore.getState().select(null);
      useCalendarStore.getState().setDraft(null);
      setMealEdit(null);
      setCareBlock(block);
      showPanel();
    },
    [showPanel],
  );
  // A dinner opens in the panel, in place of whatever else was there.
  const openMeal = useCallback(
    (date: string, meal: Meal | undefined) => {
      useCalendarStore.getState().select(null);
      useCalendarStore.getState().setDraft(null);
      setCareBlock(null);
      setMealEdit({ date, meal });
      showPanel();
    },
    [showPanel],
  );
  const myRole = data.people.find((p) => p.id === me)?.role;
  const care = useCareBands(data, myRole === 'adult' || myRole === 'kid', openBlock);
  // The handoffs the switch keeps off the grid still need a person: the Family band counts them per day.
  const hiddenOpen = useMemo(() => {
    const byDay = new Map<string, number>();
    for (const i of data.hiddenHandoffs) if (i.open === true && i.status !== 'cancelled') byDay.set(dayOf(i.start), (byDay.get(dayOf(i.start)) ?? 0) + 1);
    return byDay;
  }, [data.hiddenHandoffs]);
  const openOnes = useMemo(() => openHandoffs(data.toggled), [data.toggled]);
  // A plain click on empty stage (the month's and lanes' cells, not a button or an event) deselects too.
  const clearOnEmpty = useCallback(
    (event: MouseEvent<HTMLElement>) => {
      if (event.target instanceof Element && !event.target.closest('button, a, input, select, textarea, [role="dialog"]')) deselect();
    },
    [deselect],
  );

  const selected: Instance | undefined = selectedIn(answer?.instances, selectedKey);
  const selectedObject = selected ? answer?.objects.find((o) => o.id === selected.object) : undefined;

  // What was added is said with Undo; an event on a day the view does not show also has a way there.
  const announce = (event: EventFields, id: string | null) => {
    const start = event.start;
    const added = start ? ('date' in start ? start.date : start.dateTime.slice(0, 10)) : '';
    const outside = added !== '' && answer !== null && !(added >= answer.from && added < answer.to);
    announceAdded(event, id, outside ? () => store.goTo(added) : undefined, data.tz);
  };
  const submitEntry = async (entry: EntrySubmit) => {
    const event: EventFields = { ...eventFromParse(entry.parse), ...entry.edits };
    const id = await createEvent({ event, collections: data.collections, people: data.people, me, calendar: entry.calendar, entry: { text: entry.text, now: entry.now, ...(ctx.viewStart ? { view: ctx.viewStart } : {}), edits: entry.edits } });
    setEntryOpen(false);
    announce(event, id);
  };
  const moreFromEntry: Parameters<typeof ChipEntry>[0]['onMore'] = (text, parse) => {
    const day = parse.start?.slice(0, 10) ?? anchor;
    const minutes = (value: string | null, fallback: number | null) => (value && value.length > 10 ? Number(value.slice(11, 13)) * 60 + Number(value.slice(14, 16)) : fallback);
    setCareBlock(null);
    setMealEdit(null);
    store.setDraft({
      title: parse.title || text,
      day,
      from: parse.allDay ? null : minutes(parse.start, 9 * 60),
      // An end on a later day (a night shift typed in) stays past 1440, as the draft keeps it.
      to: parse.allDay ? null : (minutes(parse.end, (minutes(parse.start, 9 * 60) ?? 540) + 60) ?? 600) + (parse.end && parse.end.length > 10 ? Math.max(0, daysBetween(day, parse.end.slice(0, 10))) * 1440 : 0),
      for: parse.for,
      location: parse.place?.text ?? '',
      rrule: parse.repeat?.rrule ?? '',
      calendar: calendarOf(parse),
      ...(parse.tzid !== data.tz ? { zone: parse.tzid } : {}),
      ...(parse.guests.length > 0 ? { guests: parse.guests.map((g) => ({ email: g.email, ...(g.name ? { name: g.name } : {}) })) } : {}),
    });
    setEntryOpen(false);
    showPanel();
  };

  // New event here (an empty Month cell's menu): the all-day popover for that day, as a press in the all-day row opens it.
  const newOnDay = (day: string) => {
    setSlot(null);
    setDaySlot(spanBetween(day, day));
  };
  const fromSlot = (event: EventFields) => {
    setFocus(null);
    setSlot(null);
    setDaySlot(null);
    void createEvent({ event, collections: data.collections, people: data.people, me });
  };
  const draftFromSlot = (next: EventDraft) => {
    setFocus(null);
    setSlot(null);
    setDaySlot(null);
    setCareBlock(null);
    setMealEdit(null);
    store.setDraft({ ...next, calendar: defaultCalendar() });
    showPanel();
  };

  // One thing at a time in the panel: an event, a new event, a dinner or a care day. The heading is in the docked bar.
  const cardOn = selected !== undefined && card;
  const panel: { title: string; wide: boolean; onClose: () => void; content: ReactNode } | null = selected
    ? cardOn
      ? null
      : { title: 'Event', wide: false, onClose: deselect, content: <EventPanel key={drawnKey(selected)} instance={selected} object={selectedObject} people={data.people} collection={data.collections.find((c) => c.id === selected.collection)} tz={data.tz} changedElsewhere={changedElsewhere === selected.object} onClose={deselect} grown={grown} {...(grownScope ? { startScope: grownScope } : {})} /> }
    : draft
      ? {
          title: 'New event',
          wide: false,
          onClose: () => store.setDraft(null),
          content: (
            <NewEventPanel
              draft={draft}
              people={data.people}
              tz={data.tz}
              onChange={store.setDraft}
              onCreate={(event, calendar) => {
                void createEvent({ event, collections: data.collections, people: data.people, me, calendar }).then((id) => announce(event, id));
                store.setDraft(null);
              }}
              onClose={() => store.setDraft(null)}
            />
          ),
        }
      : mealEdit
        ? {
            title: `Dinner, ${longDayLabel(mealEdit.date)}`,
            wide: true,
            onClose: () => setMealEdit(null),
            content: (
              <div className="px-5 py-4">
                <MealForm key={mealEdit.date} date={mealEdit.date} meal={mealEdit.meal} people={data.people} onClose={() => setMealEdit(null)} />
              </div>
            ),
          }
        : careBlock
          ? { title: 'Care', wide: false, onClose: () => setCareBlock(null), content: <CareDaySide key={careBlock} block={careBlock} people={data.people} canEdit={myRole === 'adult'} events={handoffLinks(answer?.instances ?? [], careBlock, data.people)} onOpenEvent={open} onForm={openCareForm} /> }
          : entryOpen
            ? { title: 'New event', wide: false, onClose: () => setEntryOpen(false), content: <EntryPanelNote /> }
            : null;

  const shown = moving || careForm ? null : panel;
  // With nothing selected the panel has nothing to say: it closes (the grid gets its width back) and opens when something is chosen. The person's own toggle still opens it empty, which this leaves alone until the next time something closes.
  // Judged on what is chosen, not on the content found: an event made a moment ago can be missing from the answer for a render while its id changes, and the panel must stay open then.
  const nothingChosen = !selectedKey && !draft && !mealEdit && !careBlock && !entryOpen && !moving && !careForm;
  usePanelSide(over, shown !== null);
  // The floating sheet closes on Escape and on a press outside (Frameer sets the panel closed): with something chosen, that closes what it shows too. While the content is only missing for a render (an event made a moment ago changes its id), the sheet is opened again instead.
  const panelOpen = useNavigationStore((s) => s.sidePanelOpen);
  const wasOpen = useRef(false);
  // A press on an event block closes the sheet too (it is outside it), then the block's own click chooses it or, if it is the open one, deselects it: that click decides, so the press leaves the selection alone.
  const pressedBlock = useRef(0);
  useEffect(() => {
    const down = (event: PointerEvent) => {
      pressedBlock.current = event.target instanceof Element && event.target.closest('[data-testid="event-block"]') !== null ? performance.now() : 0;
    };
    const key = () => {
      pressedBlock.current = 0;
    };
    window.addEventListener('pointerdown', down, true);
    window.addEventListener('keydown', key, true);
    return () => {
      window.removeEventListener('pointerdown', down, true);
      window.removeEventListener('keydown', key, true);
    };
  }, []);
  useEffect(() => {
    const closed = wasOpen.current && !panelOpen;
    wasOpen.current = panelOpen;
    if (!closed || nothingChosen || cardOn) return;
    if (performance.now() - pressedBlock.current < 400) return;
    if (shown) shown.onClose();
    else showPanel();
  }, [panelOpen]); // eslint-disable-line react-hooks/exhaustive-deps -- reacts to the panel closing only
  useEffect(() => {
    if (!nothingChosen) return;
    useNavigationStore.getState().setSidePanelOpen(false);
  }, [nothingChosen]);
  // Closing the card deselects the event; Escape and Close hand focus back to its block.
  const closeCard = useCallback(
    (viaKey: boolean) => {
      const key = useCalendarStore.getState().selectedKey;
      deselect();
      if (viaKey && key) requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-testid="event-block"][data-key="${CSS.escape(key)}"] button`)?.focus({ preventScroll: true }));
    },
    [deselect],
  );
  const growCard = useCallback((scope: EditScope) => {
    setCard(false);
    setGrown(true);
    setGrownScope(scope);
    showPanel();
  }, [showPanel]);

  return (
    <MealMoveContext.Provider value={openMove}>
    <div className="flex h-full min-h-0 flex-col" data-testid="calendar">
      {shown ? (
        <PanelContent title={shown.title} onClose={shown.onClose} wide={shown.wide}>
          {shown.content}
        </PanelContent>
      ) : null}
      {cardOn && selected ? (
        <EventCard eventKey={selected.key} scroller={scroller} label={selected.summary} onClose={closeCard}>
          <EventPanel key={drawnKey(selected)} instance={selected} object={selectedObject} people={data.people} collection={data.collections.find((c) => c.id === selected.collection)} tz={data.tz} changedElsewhere={changedElsewhere === selected.object} onClose={() => closeCard(true)} card={{ onMore: growCard }} />
        </EventCard>
      ) : null}
      {careForm?.kind === 'swap' ? <SwapForm block={careForm.block} childName={careForm.childName} date={careForm.date} days={careForm.days} people={careForm.people} onClose={() => setCareFormOpen(null)} host="panel" /> : null}
      {careForm?.kind === 'sick' ? <SickForm child={careForm.child} date={careForm.date} people={careForm.people} placeNames={careForm.placeNames} onClose={() => setCareFormOpen(null)} host="panel" /> : null}
      {moving ? <MoveMealForm key={moving.id} meal={moving} taken={new Set(data.meals.filter((m) => m.id !== moving.id).map((m) => m.date))} onClose={() => setMoveOpen(null)} host="panel" /> : null}
      <div ref={scroller} {...stageScroll} onKeyDown={onBlockChord} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        {entryOpen ? (
          <div className="sticky top-0 z-30 h-0">
            <div className="absolute inset-x-0 top-0 border-b border-[var(--line)] bg-[var(--paper)] shadow-[var(--shadow-float)]">
              <ChipEntry ctx={ctx} people={data.people} onSubmit={(entry) => void submitEntry(entry)} onCancel={() => setEntryOpen(false)} onMore={moreFromEntry} />
            </div>
          </div>
        ) : null}
        {!data.loaded ? (
          <LoadState failed={failed} />
        ) : view === 'agenda' ? (
          <AgendaView data={data} care={care.lines} onOpen={open} menuFor={menus.menuFor} onMeal={(date, meal) => openMeal(date, meal)} />
        ) : view === 'year' ? (
          <Suspense fallback={<LoadState failed={false} />}>
            <YearView anchor={anchor} today={data.today.date} tz={data.tz} firstDay={firstDay} collections={data.collections} toggles={toggles} onDay={(day) => { store.goTo(day); store.setView('day'); }} onFocusDay={store.goTo} />
          </Suspense>
        ) : view === 'month' ? (
          <div onClick={clearOnEmpty}>
            <MonthView objects={answer?.objects ?? []} collections={data.collections} tz={data.tz} onNewEvent={newOnDay} ghost={daySlot} anchor={anchor} instances={data.instances} looks={data.looks} birthdays={data.birthdays} holidays={data.holidays} people={data.people} today={data.today.date} onOpen={open} menuFor={menus.menuFor} onDay={(day) => { store.goTo(day); store.setView('day'); }} />
          </div>
        ) : view === 'lanes' ? (
          <div onClick={clearOnEmpty}>
            <LanesView objects={answer?.objects ?? []} tz={data.tz} days={data.days} instances={data.instances} looks={data.looks} people={data.people} collections={data.collections} toggles={toggles} today={data.today.date} onOpen={open} menuFor={menus.menuFor} bandsFor={care.bandsFor} careFor={care.lineFor} />
          </div>
        ) : (
          <WeekSlide
            onWeek={view === 'week' || view === 'day' ? (by) => store.shift(by < 0 ? -1 : 1) : undefined}
            span={view === 'day' ? 1 : 7}
            days={data.days}
            instances={data.instances}
            looks={data.looks}
            planning={data.planning}
            bands={toggles.band === false ? NO_BANDS : care.allDay}
            careLines={care.lines}
            careKids={care.kids}
            openHandoffs={hiddenOpen}
            daySlot={daySlot}
            onDaySlot={(span) => {
              if (span) setSlot(null);
              setDaySlot(span);
            }}
            objects={answer?.objects ?? []}
            collections={data.collections}
            tz={data.tz}
            meals={data.meals}
            birthdays={data.birthdays}
            holidays={data.holidays}
            people={data.people}
            today={data.today}
            selectedKey={selectedKey}
            canEditMeals={data.canEditMeals}
            slot={slot}
            onSlot={(next) => {
              if (next) {
                setDaySlot(null);
                setFocus(null);
              }
              setSlot(next);
            }}
            onOpen={open}
            menuFor={menus.menuFor}
            onEmpty={deselect}
            onDayFocus={(day, from) => setFocus({ day, from })}
            spot={focus}
            onDayOpen={(day) => {
              store.goTo(day);
              store.setView('day');
            }}
            onMeal={(date, meal) => openMeal(date, meal)}
          />
        )}
      </div>
      {printing && data.loaded ? <PrintSheet mode={printing} days={data.days} from={data.from} to={data.to} anchor={anchor} instances={data.instances} people={data.people} holidays={data.holidays} birthdays={data.birthdays} onDone={() => setPrinting(null)} /> : null}
      {/* Above the status line, outside the scroll: the grid scrolls to 07:00 and would take it out of sight. */}
      {data.loaded && view !== 'year' && data.toggled.length === 0 && viewMode(toggles, others) === 'work' ? <WorkEmpty collections={data.collections} period={WHEN[view]} /> : null}
      {data.status ? <StatusLine status={data.status} open={openOnes ? { text: openOnes.text, onGo: () => open(openOnes.first) } : null} /> : null}
      {slot ? <DragPopover key={`${slot.day}-${slot.from}-${slot.to}`} slot={slot} people={data.people} tz={data.tz} onSave={fromSlot} onMore={draftFromSlot} onClose={() => { setSlot(null); setFocus(null); }} /> : null}
      {daySlot ? <DragPopover key={`${daySlot.day}-${daySlot.endDay}`} days={daySlot} people={data.people} tz={data.tz} onSave={fromSlot} onMore={draftFromSlot} onClose={() => setDaySlot(null)} /> : null}
    </div>
    </MealMoveContext.Provider>
  );
}

export function CalendarPage() {
  const isMobile = useIsMobile();
  const household = useHouseholdStore((s) => s.household);
  const me = useAuthStore((s) => s.me?.id);
  const people = household?.people;
  const tz = household?.timeZone ?? 'Europe/Amsterdam';
  const firstDay = useFirstDay();
  // The people are keyed by id so a renamed person does not restart the store.
  const peopleKey = people?.map((p) => p.id).join(',') ?? '';
  useEffect(() => {
    if (!people) return;
    return useCalendarStore.getState().start(tz, people, firstDay);
  }, [tz, firstDay, peopleKey, me]); // eslint-disable-line react-hooks/exhaustive-deps -- restart on the ids, not on every household update
  // The store has no day until the start above ran. Views drawn for "" would have days without a date ("NaN"), all under one key, and React leaves such columns on the page when the real days come.
  const hasDay = useCalendarStore((s) => s.anchor !== '');
  // After the start above, so the day of a link (?date&event) is not replaced by today.
  useCalendarSearch(people !== undefined);
  if (!household) return <p role="status" className="px-6 py-8 text-sm text-[var(--ink-2)]">Loading the household…</p>;
  return (
    <>
      {!hasDay ? null : isMobile ? <PhoneCalendar /> : <Desktop />}
      <GuestChangePrompt />
    </>
  );
}
