/**
 * @file calendarStore.ts
 * @description The calendar's state: which view (day, week, month, lanes) and which day it is on, now in the household's zone (it ticks each minute while the calendar is open, and at midnight a view that showed today follows the new day: the week that was this week moves on to the new week), the People toggles, the calendars, and the window being shown (a window seen in this session at once, else the cached answer, then the server's, then every change from the queue and the realtime topics). The answer always belongs to the window on screen: a new week shows an empty grid until its own answer arrives, never the previous week's events. It asks the sync layer for windows and follows its events (a realtime refresh that answers after the person paged on is kept for its own window and not shown); it never calls the server itself. Selectors are pure functions in features/calendar (filter, status, layout).
 * Used by: the calendar page, the pane's mini month and People toggles, and the phone's Calendar tab.
 */
import { create } from 'zustand';
import { devtools, persist } from 'zustand/middleware';
import { toastInfo, toastWarning } from '@frameer/components';
import { getCollections } from '@/api/calendarApi';
import type { CalCollection, RangeAnswer, Reminder } from '@/api/davTypes';
import { setFixturePeople } from '@/api/fixtures/fixtureServer';
import { fixtureMode } from '@/api/fixtures/mode';
import type { Person } from '@/api/types';
import { addDays, addMonths, daysBetween, monthGrid, monthStart, nowIn, weekStart } from '@/lib/calendarDates';
import type { FirstDay } from '@/lib/firstDay';
import { applyViewMode, DEFAULT_TOGGLES, type Toggles, type ViewMode } from '@/lib/calendarFilter';
import { syncEvents } from '@/sync/engine/events';
import { watchCollections } from '@/sync/engine';
import { loadWindow, prefetchWindow, readWindow, watchWindow, windowKey, type WindowSpec } from '@/sync/dav/windows';

/** Created events whose temporary id was swapped for the real one (temp -> real), so a click on a block that has not been redrawn yet still selects the event the server knows. */
const replacedIds = new Map<string, string>();

/** The key the server's answer will use for an instance whose object got its real id. */
function currentKey(key: string): string {
  for (const [from, to] of replacedIds) if (key.startsWith(`${from}/`)) return to;
  return key;
}

/** The key of the calendars in the device's answers: a phone that is reloaded with no network still knows which calendar a new event goes in. */
const COLLECTIONS_ANSWER = 'calendar/collections';
const answers = () => import('@/sync/answerCache');

/** How many windows the session remembers in memory (the device keeps its own twelve). */
const SEEN_WINDOWS = 12;
const seen = new Map<string, RangeAnswer>();

function remember(spec: WindowSpec, answer: RangeAnswer): void {
  const key = windowKey(spec);
  seen.delete(key);
  seen.set(key, answer);
  for (const oldest of seen.keys()) {
    if (seen.size <= SEEN_WINDOWS) break;
    seen.delete(oldest);
  }
}

/** The answer a window shows before anything is fetched: the one seen in this session, or the one on screen when it is this window, else nothing. */
export function answerFor(spec: WindowSpec, shown: RangeAnswer | null): RangeAnswer | null {
  const known = seen.get(windowKey(spec));
  if (known) return known;
  return shown && shown.from === spec.from && shown.to === spec.to && shown.tz === spec.tz ? shown : null;
}

/** Forgets what the session has seen (tests, sign-out). */
export function forgetSeenWindows(): void {
  seen.clear();
}

/** The Year view loads its own twelve months (useYearData); the store's window for it is the month of the anchor, which keeps the pane, the status line and the day it opens in step. */
export type CalendarView = 'day' | 'week' | 'month' | 'lanes' | 'agenda' | 'year' | 'three';

/** The phone's three days are swiped a day (or, flicked, three) at a time: its window is a four-week block with two weeks either side, so the days a swipe brings in are already there and the window (and its fetch) changes once in four weeks, not on every swipe. */
const THREE_BLOCK = 28;
const THREE_MARGIN = 14;
const BLOCK_EPOCH = '2001-01-01';
function threeWindow(anchor: string, tz: string): WindowSpec {
  const block = addDays(BLOCK_EPOCH, Math.floor(daysBetween(BLOCK_EPOCH, anchor) / THREE_BLOCK) * THREE_BLOCK);
  return { from: addDays(block, -THREE_MARGIN), to: addDays(block, THREE_BLOCK + THREE_MARGIN), tz };
}

/** Days the Agenda shows a page: four weeks from the anchor. More pages add 28 days each up to two pages (the server answers at most 62 days). */
export const AGENDA_DAYS = 28;
export const AGENDA_MAX_DAYS = 2 * AGENDA_DAYS;

/** The window a view shows around a day. A week (Week, Lanes, the phone's strip) starts on the household's first day (`first`), and a month shows six whole weeks from it (42 days, under the server's 62). */
export function windowFor(view: CalendarView, anchor: string, tz: string, first: FirstDay, agendaDays = AGENDA_DAYS): WindowSpec {
  switch (view) {
    case 'agenda':
      return { from: anchor, to: addDays(anchor, agendaDays), tz };
    case 'day':
      return { from: anchor, to: addDays(anchor, 1), tz };
    case 'three':
      return threeWindow(anchor, tz);
    case 'year':
    case 'month': {
      const from = monthGrid(anchor, first)[0]?.[0] ?? monthStart(anchor);
      return { from, to: addDays(from, 42), tz };
    }
    default: {
      const from = weekStart(anchor, first);
      return { from, to: addDays(from, 7), tz };
    }
  }
}

/** The anchor one step away: a day, a week or a month, by view. */
export function stepAnchor(view: CalendarView, anchor: string, direction: 1 | -1): string {
  if (view === 'agenda') return addDays(anchor, AGENDA_DAYS * direction);
  if (view === 'day') return addDays(anchor, direction);
  if (view === 'three') return addDays(anchor, 3 * direction);
  if (view === 'month') return addMonths(anchor, direction);
  if (view === 'year') return addMonths(anchor, 12 * direction);
  return addDays(anchor, 7 * direction);
}

/**
 * Where a view goes when the day turns (`before` was today, `after` is): a view that showed today follows it, so a
 * tab left open over midnight shows the new day, and the week that was this week becomes the new week on its first day.
 * Null when the view stays (it showed another period, or still holds the new day).
 */
export function followToday(view: CalendarView, anchor: string, tz: string, first: FirstDay, agendaDays: number, before: string, after: string): string | null {
  if (before === after) return null;
  if (view === 'year') return anchor.slice(0, 4) === before.slice(0, 4) && after.slice(0, 4) !== before.slice(0, 4) ? after : null;
  if (view === 'month') return monthStart(anchor) === monthStart(before) && monthStart(after) !== monthStart(before) ? after : null;
  // The Agenda starts at its anchor: one that started today starts at the new today.
  if (view === 'agenda') return anchor === before ? after : null;
  const shown = windowFor(view, anchor, tz, first, agendaDays);
  const had = before >= shown.from && before < shown.to;
  const has = after >= shown.from && after < shown.to;
  return had && !has ? after : null;
}

/** A new event being written in the full panel. Times are minutes after midnight on `day` (an end on the next day is 1440 or more); null for an all-day event. */
export interface EventDraft {
  title: string;
  day: string;
  /** The last day of an all-day event over several days (included); unset for one day. */
  endDay?: string | undefined;
  from: number | null;
  to: number | null;
  for: string[];
  location: string;
  rrule: string;
  calendar: 'family' | 'personal';
  /** Needs the household’s car. */
  car?: boolean;
  /** Minutes of travel before the start (none when unset). */
  travel?: number;
  /** The zone the event keeps its times in; unset for the household's. The times typed are that zone's own clock (09:00 in New York is 15:00 here). */
  zone?: string;
  /** The Message-ID of the mail the event is made from ("Make an event from this mail…"); written once, when the event is created. */
  source?: string;
  /** The video call added in the panel (an address on a service Join knows). */
  conference?: string;
  /** The people invited; the invitations go out when the event is created. */
  guests?: Array<{ email: string; name?: string }>;
  /** Notes the event starts with: the name of a mail's attachment dropped on the calendar. */
  notes?: string;
  /** The reminders the person chose; unset until they do, and the calendar's default is added then. An empty list is "None". */
  reminders?: Reminder[];
}

interface CalendarState {
  view: CalendarView;
  anchor: string;
  tz: string;
  /** The household's first day of the week, which the week and month windows start from. */
  firstDay: FirstDay;
  /** Now in the household's zone, ticking each minute while the calendar is open: today and the now line. */
  now: { date: string; minutes: number };
  toggles: Toggles;
  collections: CalCollection[];
  answer: RangeAnswer | null;
  loading: boolean;
  /** True once the window on screen has had the server’s answer (or failed): before that `answer` may be a cached or remembered one that lacks what was just made. */
  settled: boolean;
  /** True when the window could not be loaded and nothing is cached. */
  failed: boolean;
  /** The key of the instance whose details show in the side panel. */
  selectedKey: string | null;
  /** The object a 412 told us changed elsewhere. */
  changedElsewhere: string | null;
  /** The new event the full panel shows, or null. */
  draft: EventDraft | null;
  /** How many days the Agenda shows from the anchor (28, or 56 after "Show more"). */
  agendaDays: number;

  /** Loads the calendars and the current window, and follows the sync layer until the returned function runs. */
  start: (tz: string, people: readonly Person[], firstDay: FirstDay) => () => void;
  setView: (view: CalendarView) => void;
  /** Adds a page of days to the end of the Agenda (up to two pages). */
  moreAgenda: () => void;
  goTo: (date: string) => void;
  shift: (direction: 1 | -1) => void;
  today: () => void;
  togglePerson: (id: string) => void;
  /** Shows this person and hides every other of `all`; Everyone and Work stay as they are. */
  showOnlyPerson: (id: string, all: readonly string[]) => void;
  toggleEveryone: () => void;
  toggleWork: () => void;
  toggleHandoffs: () => void;
  toggleCalendar: (id: string) => void;
  toggleHolidays: () => void;
  /** One click on the View choice: Everything or Mine set the switches (others = the other people's ids). */
  setViewMode: (mode: ViewMode, others: readonly string[]) => void;
  select: (key: string | null) => void;
  setDraft: (draft: EventDraft | null) => void;
  reload: () => Promise<void>;
}

/** Saved settings from before version 2 had a Family calendar toggle, whose value carries over to Everyone; version 3 had a Care toggle, which is gone; before version 5 there was no Public holidays toggle, which starts on. */
export function migrateSaved(saved: unknown, version: number): { view?: CalendarView; toggles: Toggles } {
  const old = (typeof saved === 'object' && saved !== null ? saved : {}) as { view?: CalendarView; toggles?: Partial<Toggles> & { family?: boolean } };
  const toggles = old.toggles ?? {};
  return {
    ...(old.view ? { view: old.view } : {}),
    toggles: {
      hiddenPeople: toggles.hiddenPeople ?? DEFAULT_TOGGLES.hiddenPeople,
      everyone: (version < 2 ? toggles.family : toggles.everyone) ?? DEFAULT_TOGGLES.everyone,
      work: version < 8 ? DEFAULT_TOGGLES.work : (toggles.work ?? DEFAULT_TOGGLES.work),
      holidays: toggles.holidays ?? DEFAULT_TOGGLES.holidays,
      handoffs: toggles.handoffs ?? DEFAULT_TOGGLES.handoffs,
      hiddenCalendars: toggles.hiddenCalendars ?? DEFAULT_TOGGLES.hiddenCalendars,
      band: toggles.band ?? DEFAULT_TOGGLES.band,
      // Version 7 added the Family calendars switch (the Work view); before 2 the same word meant Everyone.
      ...(version >= 7 && toggles.family === false ? { family: false } : {}),
      // Version 8 added the plain events switch (the Work view) and made Work calendars start on.
      ...(version >= 8 && toggles.plain === false ? { plain: false } : {}),
    },
  };
}

let loadToken = 0;
let unwatchWindow: (() => void) | null = null;
const MINUTE_MS = 60_000;
let minuteTimer: ReturnType<typeof setTimeout> | null = null;

export const useCalendarStore = create<CalendarState>()(
  devtools(
    persist(
      (set, get) => {
        const spec = () => windowFor(get().view, get().anchor, get().tz, get().firstDay, get().agendaDays);

        const load = async () => {
          const token = ++loadToken;
          const current = spec();
          unwatchWindow?.();
          unwatchWindow = watchWindow(current);
          const first = answerFor(current, get().answer);
          set({ answer: first, loading: first === null, settled: false, failed: false }, false, 'load');
          try {
            const loaded = await loadWindow(current, (cached) => {
              if (token !== loadToken) return;
              remember(current, cached);
              set({ answer: cached }, false, 'cached');
            });
            if (token !== loadToken) return;
            remember(current, loaded.answer);
            // A 304 or the device's copy is what the cached callback already showed: only the flags move, and the grid is not drawn again.
            set({ ...(loaded.source === 'network' ? { answer: loaded.answer } : {}), loading: false, settled: true, failed: false }, false, 'loaded');
            watchCollections(loaded.answer.collections.map((collection) => collection.id));
            // The windows either side are fetched and remembered, so the next page (or a swipe over a block's edge) shows at once, and the tablet's week slides real days in (WeekSlide reads them with answerFor).
            const span = daysBetween(current.from, current.to);
            const around: WindowSpec[] =
              get().view === 'three'
                ? [threeWindow(addDays(get().anchor, -THREE_BLOCK), current.tz), threeWindow(addDays(get().anchor, THREE_BLOCK), current.tz)]
                : [{ ...current, from: addDays(current.from, -span), to: current.from }, { ...current, from: current.to, to: addDays(current.to, span) }];
            for (const near of around) {
              void prefetchWindow(near).then((answer) => {
                if (answer && !seen.has(windowKey(near))) remember(near, answer);
              });
            }
          } catch {
            if (token === loadToken) set({ loading: false, settled: true, failed: get().answer === null }, false, 'loadFailed');
          }
        };

        return {
          view: 'week',
          anchor: '',
          tz: 'UTC',
          firstDay: 1,
          now: { date: '', minutes: 0 },
          toggles: DEFAULT_TOGGLES,
          collections: [],
          answer: null,
          loading: false,
          settled: false,
          failed: false,
          selectedKey: null,
          changedElsewhere: null,
          draft: null,
          agendaDays: AGENDA_DAYS,

          start: (tz, people, firstDay) => {
            if (fixtureMode()) {
              const byName = (name: string) => people.find((person) => person.name.toLowerCase() === name)?.id;
              const ids = { jelle: byName('jelle'), mila: byName('mila'), nina: byName('nina'), tim: byName('tim'), pip: byName('pip') };
              setFixturePeople(Object.fromEntries(Object.entries(ids).filter((entry): entry is [string, string] => entry[1] !== undefined)));
            }
            const now = nowIn(tz);
            set({ tz, firstDay, now, ...(get().anchor === '' ? { anchor: now.date } : {}) }, false, 'start');
            // Now ticks on the minute; when the day turns, a view that showed today follows it.
            const tick = () => {
              const next = nowIn(get().tz);
              const before = get().now.date;
              set({ now: next }, false, 'tick');
              const anchor = followToday(get().view, get().anchor, get().tz, get().firstDay, get().agendaDays, before, next.date);
              if (anchor) get().goTo(anchor);
              arm();
            };
            const arm = () => {
              minuteTimer = setTimeout(tick, MINUTE_MS - (Date.now() % MINUTE_MS) + 50);
            };
            if (minuteTimer !== null) clearTimeout(minuteTimer);
            arm();
            // The device's copy first (it answers at once, and is all there is with no network), then the server's, which replaces it.
            void answers()
              .then((cache) => cache.getAnswer<CalCollection[]>(COLLECTIONS_ANSWER))
              .then((kept) => {
                if (kept && get().collections.length === 0) set({ collections: kept.body }, false, 'collections/kept');
              })
              .catch(() => undefined);
            void getCollections()
              .then((collections) => {
                set({ collections }, false, 'collections');
                void answers().then((cache) => cache.putAnswer(COLLECTIONS_ANSWER, collections)).catch(() => undefined);
              })
              .catch(() => undefined);
            void load();
            const stop = syncEvents.subscribe((event) => {
              switch (event.type) {
                case 'windows-changed': {
                  // The window asked for is the one the answer is kept under; it is shown only while it is still on screen.
                  const asked = spec();
                  const token = loadToken;
                  void readWindow(asked).then((answer) => {
                    if (!answer) return;
                    remember(asked, answer);
                    if (token !== loadToken || windowKey(spec()) !== windowKey(asked)) return;
                    set({ answer }, false, 'windows-changed');
                  });
                  break;
                }
                case 'conflicts':
                  toastInfo('Someone changed the same thing a moment ago; yours was kept.');
                  break;
                case 'id-replaced':
                  // A created event got its real id: the panel that shows it keeps showing it, and a block drawn before the swap still selects it.
                  replacedIds.set(event.from, event.to);
                  if (get().selectedKey?.startsWith(`${event.from}/`)) set({ selectedKey: event.to }, false, 'id-replaced');
                  break;
                case 'changed-elsewhere':
                  set({ changedElsewhere: event.objectId }, false, 'changed-elsewhere');
                  break;
                case 'sync-error':
                  if (event.permanent) toastWarning(event.message);
                  break;
                default:
                  break;
              }
            });
            return () => {
              stop();
              if (minuteTimer !== null) clearTimeout(minuteTimer);
              minuteTimer = null;
              unwatchWindow?.();
              unwatchWindow = null;
              loadToken += 1;
            };
          },

          setView: (view) => {
            set({ view, agendaDays: AGENDA_DAYS }, false, 'setView');
            void load();
          },
          moreAgenda: () => {
            set({ agendaDays: Math.min(get().agendaDays + AGENDA_DAYS, AGENDA_MAX_DAYS) }, false, 'moreAgenda');
            void load();
          },
          goTo: (date) => {
            set({ anchor: date, agendaDays: AGENDA_DAYS }, false, 'goTo');
            void load();
          },
          shift: (direction) => get().goTo(stepAnchor(get().view, get().anchor, direction)),
          today: () => {
            const now = nowIn(get().tz);
            set({ now }, false, 'today');
            get().goTo(now.date);
          },
          togglePerson: (id) => {
            const hidden = get().toggles.hiddenPeople;
            set({ toggles: { ...get().toggles, hiddenPeople: hidden.includes(id) ? hidden.filter((p) => p !== id) : [...hidden, id] } }, false, 'togglePerson');
          },
          showOnlyPerson: (id, all) => set({ toggles: { ...get().toggles, hiddenPeople: all.filter((other) => other !== id) } }, false, 'showOnlyPerson'),
          toggleEveryone: () => set({ toggles: { ...get().toggles, everyone: !get().toggles.everyone } }, false, 'toggleEveryone'),
          toggleWork: () => set({ toggles: { ...get().toggles, work: !get().toggles.work } }, false, 'toggleWork'),
          toggleHandoffs: () => set({ toggles: { ...get().toggles, handoffs: !get().toggles.handoffs } }, false, 'toggleHandoffs'),
          toggleCalendar: (id) => {
            const hidden = get().toggles.hiddenCalendars ?? [];
            set({ toggles: { ...get().toggles, hiddenCalendars: hidden.includes(id) ? hidden.filter((c) => c !== id) : [...hidden, id] } }, false, 'toggleCalendar');
          },
          setViewMode: (mode, others) => set({ toggles: applyViewMode(get().toggles, mode, others) }, false, 'setViewMode'),
          toggleHolidays: () => set({ toggles: { ...get().toggles, holidays: !get().toggles.holidays } }, false, 'toggleHolidays'),
          select: (key) => set({ selectedKey: key === null ? null : currentKey(key), changedElsewhere: null, ...(key ? { draft: null } : {}) }, false, 'select'),
          setDraft: (draft) => set({ draft, ...(draft ? { selectedKey: null } : {}) }, false, 'setDraft'),
          reload: load,
        };
      },
      { name: 'harbour-calendar', version: 8, partialize: (s) => ({ view: s.view, toggles: s.toggles }), migrate: migrateSaved },
    ),
    { name: 'CalendarStore' },
  ),
);
