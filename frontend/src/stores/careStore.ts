/**
 * @file careStore.ts
 * @description The care week and the plan, each kept on the device as it arrives and shown from it before the network answers (never cleared to load): weeks by their first day, the household's Monday or Sunday (each asked again with its version as `If-None-Match`, so an unchanged week costs a 304), the places, the care day's axis, the selected block and its day with the panel, the plan, and the care day for Add care. Every `care` message from the server, every write of this device and a minute passing ask again. The selected day that could not be loaded (and is not held) says so (`dayFailed`), and the day, the week and the plan each have a Try again (`retryDay`, `refresh`, `retryPlan`). A `403` means the screen is not for this person: the state says `forbidden` and nothing more is asked. Writes go through careApi and end by asking again, so the screen shows what the server computed.
 * Used by: the care week, the day panel, the plan and the Family pane.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { responseStatus } from '@/api/calendarApi';
import { seriesChange, type CareSeries } from '@/lib/careSeries';
import { getCareContacts, createAway, createPlace, deleteAwayDays, deletePlace, deleteRule, deleteSeries, patchRule, replaceSeries, getDay, getPlaces, getPlan, getSettings, getWeek, patchHandoffs, patchPlace, postSick, saveRules, subscribeCare, swapDay } from '@/api/careApi';
import type { CareAsk, CareDayAnswer, CarePlace, CarePlan, CareSettings, CareWeek, PlaceFields, RuleDraft, SickChoice, SickResult } from '@/api/careTypes';
import { useHouseholdStore } from '@/stores/householdStore';
import { DEFAULT_AXIS, axisOf, type CareAxis } from '@/lib/careWeek';
import { PLAN_KEY, keepCare, keptCare, weekKey } from './careAnswers';

interface CareState {
  /** The first day (the household's Monday or Sunday) of the week on show; empty until `start` sets it. */
  anchor: string;
  weeks: Record<string, CareWeek>;
  places: CarePlace[];
  axis: CareAxis;
  plan: CarePlan | null;
  /** The key of the selected block (`<date>/<child>/<HHMM>`), or null. */
  selected: string | null;
  /** The selected block's day with its panel. */
  day: CareDayAnswer | null;
  /** The selected day could not be loaded and none is held: the panel says so with Try again. */
  dayFailed: boolean;
  /** The care day (start, midday, end), loaded once for Add care. */
  careDay: CareSettings['day'] | null;
  loading: boolean;
  failed: boolean;
  forbidden: boolean;

  /** Shows the week of `monday` (and loads the places and the care day), follows the server until the returned function runs. */
  start: (monday: string) => () => void;
  /** Loads the plan and the places, follows the server until the returned function runs. */
  startPlan: () => () => void;
  /** Loads the places (the pane lists them). */
  loadPlaces: () => Promise<void>;
  loadPlan: () => Promise<void>;
  /** Try again after the plan could not be loaded: shows loading, then asks. */
  retryPlan: () => void;
  /** Try again after the selected day could not be loaded. */
  retryDay: () => void;
  loadCareDay: () => Promise<void>;
  /** Calls a child in sick for a day; the week shows it afterwards. */
  sick: (choice: SickChoice) => Promise<SickResult>;
  /** Saves the rules of Add care; the answer says whom it asked. */
  addRules: (rules: RuleDraft[], draft: boolean) => Promise<CareAsk[]>;
  /** Changes a series: the weekdays taken out end (or go), the others change, added ones start; from a date (`from`) or whole when `from` is empty. */
  changeSeries: (series: CareSeries, rules: RuleDraft[], from: string) => Promise<CareAsk[]>;
  /** Stops a series from a date (past days stay), or removes it whole when `from` is empty. */
  removeSeries: (series: string, from: string) => Promise<void>;
  select: (key: string | null) => void;
  /** Loads more weeks than the shown one (the Agenda lists four or eight): each is shown from the device first, then asked again with its version. */
  loadWeeks: (mondays: readonly string[]) => void;
  /** Asks for the shown week and day again (the calendar does when its events change: a moved pick-up is that day's handoff). */
  refresh: () => void;

  setHandoff: (legs: string[], patch: { by?: string | null; time?: string }) => Promise<void>;
  swap: (body: { child: string; rule: string; from: string; to: string; replaces?: string[] }) => Promise<void>;
  addAway: (body: { people: string[]; from: string; to: string }) => Promise<void>;
  /** Takes a stretch of away days off (the plan's Away card). */
  removeAway: (id: string) => Promise<void>;
  savePlace: (id: string | null, fields: PlaceFields) => Promise<void>;
  removePlace: (id: string) => Promise<void>;
}

const SETTLE_MS = 250;
const MINUTE_MS = 60_000;

let token = 0;

const dateOfKey = (key: string): string => key.slice(0, 10);

/** Whether an answer says what the store already holds: the calendar draws the care row from these, so an answer that changes nothing must not give it a new object to draw again (each step to another week asked for the week, the places and the settings, and drew the grid for each). */
const same = (a: unknown, b: unknown): boolean => a === b || JSON.stringify(a) === JSON.stringify(b);

export const useCareStore = create<CareState>()(
  devtools(
    (set, get) => {
      const loadWeek = async (monday: string): Promise<void> => {
        const mine = token;
        try {
          const result = await getWeek(monday, get().weeks[monday]?.version);
          if (mine !== token) return;
          if (result.status === 'ok') {
            set((s) => ({ weeks: same(s.weeks[monday], result.week) ? s.weeks : { ...s.weeks, [monday]: result.week }, loading: false, failed: false, forbidden: false }), false, 'weekLoaded');
            keepCare(weekKey(monday), result.week);
          }
          else set({ loading: false, failed: false }, false, 'weekUnchanged');
        } catch (error) {
          if (mine !== token) return;
          if (responseStatus(error) === 403) set({ loading: false, failed: false, forbidden: true }, false, 'forbidden');
          else set({ loading: false, failed: get().weeks[monday] === undefined }, false, 'weekFailed');
        }
      };

      /** Shows the device's copy of a week the session has not seen; the network's answer, if it came first, wins. */
      const hydrateWeek = async (monday: string): Promise<void> => {
        const kept = await keptCare<CareWeek>(weekKey(monday));
        if (!kept || get().weeks[monday] !== undefined) return;
        set((s) => ({ weeks: { ...s.weeks, [monday]: kept }, loading: s.anchor === monday ? false : s.loading }), false, 'weekHydrated');
      };

      const hydratePlan = async (): Promise<void> => {
        const kept = await keptCare<CarePlan>(PLAN_KEY);
        if (!kept || get().plan !== null) return;
        set({ plan: kept, loading: false }, false, 'planHydrated');
      };

      const loadDay = async (): Promise<void> => {
        const key = get().selected;
        if (key === null) return;
        try {
          const day = await getDay(dateOfKey(key));
          if (get().selected === key) set({ day, dayFailed: false }, false, 'dayLoaded');
        } catch {
          // The week still shows; the panel keeps what it had, and says so when it had nothing.
          if (get().selected === key && get().day?.date !== dateOfKey(key)) set({ dayFailed: true }, false, 'dayFailed');
        }
      };

      const loadPlaces = async (): Promise<void> => {
        try {
          const places = await getPlaces();
          if (!same(get().places, places)) set({ places }, false, 'placesLoaded');
        } catch {
          // Names fall back to the kind's words until the next refresh.
        }
      };

      const loadContacts = async (): Promise<void> => {
        try {
          useHouseholdStore.getState().setCarers(await getCareContacts());
        } catch {
          // Their names stay as they were until the next refresh.
        }
      };

      const loadAxis = async (): Promise<void> => {
        try {
          const axis = axisOf((await getSettings()).day);
          if (!same(get().axis, axis)) set({ axis }, false, 'axisLoaded');
        } catch {
          // The seed's day is the default.
        }
      };

      const loadPlan = async (): Promise<void> => {
        const mine = token;
        try {
          const plan = await getPlan('');
          keepCare(PLAN_KEY, plan);
          if (mine === token) set({ plan, loading: false, failed: false, forbidden: false }, false, 'planLoaded');
        } catch (error) {
          if (mine !== token) return;
          if (responseStatus(error) === 403) set({ loading: false, failed: false, forbidden: true }, false, 'forbidden');
          else set({ loading: false, failed: get().plan === null }, false, 'planFailed');
        }
      };

      /** Follows the server: realtime messages, settled for a moment, and a minute passing. */
      const follow = (refresh: () => void): (() => void) => {
        let timer: ReturnType<typeof setTimeout> | null = null;
        const again = () => {
          if (timer) clearTimeout(timer);
          timer = setTimeout(refresh, SETTLE_MS);
        };
        const stopRealtime = subscribeCare(again);
        const interval = setInterval(refresh, MINUTE_MS);
        return () => {
          stopRealtime();
          clearInterval(interval);
          if (timer) clearTimeout(timer);
        };
      };

      const refreshWeek = (): void => {
        const { anchor } = get();
        if (anchor === '') return;
        void loadWeek(anchor);
        void loadDay();
        void loadContacts();
      };

      return {
        anchor: '',
        weeks: {},
        places: [],
        axis: DEFAULT_AXIS,
        plan: null,
        selected: null,
        day: null,
        dayFailed: false,
        careDay: null,
        loading: false,
        failed: false,
        forbidden: false,

        start: (monday) => {
          token += 1;
          const mine = token;
          set({ anchor: monday, selected: null, day: null, loading: get().weeks[monday] === undefined, failed: false, forbidden: false }, false, 'start');
          if (get().weeks[monday] === undefined) void hydrateWeek(monday);
          refreshWeek();
          void loadPlaces();
          void loadContacts();
          void loadAxis();
          const stop = follow(() => {
            refreshWeek();
            void loadPlaces();
            void loadContacts();
          });
          return () => {
            stop();
            set({ selected: null, day: null }, false, 'stop');
            if (token === mine) token += 1;
          };
        },

        loadWeeks: (mondays) => {
          void loadContacts();
          for (const monday of mondays) {
            if (get().weeks[monday] === undefined) void hydrateWeek(monday);
            void loadWeek(monday);
          }
        },

        startPlan: () => {
          token += 1;
          const mine = token;
          set({ loading: get().plan === null, failed: false, forbidden: false }, false, 'startPlan');
          if (get().plan === null) void hydratePlan();
          void loadPlan();
          void loadPlaces();
          // The helpers' names come with the care contacts; the plan is opened on its own now (Settings › Care plan), not after the week.
          void loadContacts();
          const stop = follow(() => {
            void loadPlan();
            void loadPlaces();
            void loadContacts();
          });
          return () => {
            stop();
            if (token === mine) token += 1;
          };
        },

        loadPlaces,

        loadPlan,

        retryPlan: () => {
          set({ loading: get().plan === null, failed: false }, false, 'retryPlan');
          void loadPlan();
        },

        retryDay: () => {
          set({ dayFailed: false }, false, 'retryDay');
          void loadDay();
        },

        loadCareDay: async () => {
          if (get().careDay !== null) return;
          try {
            set({ careDay: (await getSettings()).day }, false, 'careDay');
          } catch {
            // Add care falls back to the seed's day.
          }
        },

        sick: async (choice) => {
          const result = await postSick(choice);
          refreshWeek();
          return result;
        },

        addRules: async (rules, draft) => {
          const { asks } = await saveRules(rules, draft);
          void loadPlan();
          return asks;
        },

        changeSeries: async (series, rules, from) => {
          let asks: CareAsk[];
          if (series.draft) {
            // A draft is changed in place; it asks nobody, so the rules of a weekday added stay in the plan as drafts.
            const change = seriesChange(series, rules, from);
            for (const id of change.remove) await deleteRule(id, from);
            for (const p of change.patch) await patchRule(p.id, p.body);
            asks = change.create.length > 0 ? (await saveRules(change.create, true)).asks : [];
          } else {
            // One request: the old rules end the day before, the new ones start on the date in the same series.
            asks = (await replaceSeries(series.series, rules[0]?.start ?? from, rules)).asks;
          }
          void loadPlan();
          refreshWeek();
          return asks;
        },

        removeSeries: async (series, from) => {
          await deleteSeries(series, from);
          void loadPlan();
          refreshWeek();
        },

        refresh: refreshWeek,

        select: (key) => {
          set({ selected: key, day: key !== null && get().day?.date === dateOfKey(key) ? get().day : null, dayFailed: false }, false, 'select');
          void loadDay();
        },

        setHandoff: async (legs, patch) => {
          await patchHandoffs({ legs, ...patch });
          refreshWeek();
        },

        swap: async (body) => {
          await swapDay(body);
          set({ selected: null, day: null }, false, 'swapped');
          refreshWeek();
        },

        addAway: async (body) => {
          await createAway(body);
          void loadPlan();
        },
        removeAway: async (id) => {
          await deleteAwayDays(id);
          void loadPlan();
        },

        savePlace: async (id, fields) => {
          if (id === null) await createPlace(fields);
          else await patchPlace(id, fields);
          void loadPlaces();
          void loadPlan();
        },

        removePlace: async (id) => {
          await deletePlace(id);
          void loadPlaces();
          void loadPlan();
        },
      };
    },
    { name: 'CareStore' },
  ),
);
