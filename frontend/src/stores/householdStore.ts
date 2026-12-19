/**
 * @file householdStore.ts
 * @description The household and its people, served from the device's last answer at once and refreshed from GET /api/household (the new answer replaces the kept one), then kept fresh by the realtime `household` topic, so an open screen shows a new person or a changed name without a reload. Selectors are pure functions (with tests).
 * The household's first day of the week (`selectFirstDay`, `useFirstDay`) is kept beside the zone, so the first screen asks for the week it will show.
 * Used by: the avatar, the people screens, the account settings, the rail, and every screen that draws weeks.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { getHousehold, subscribeHousehold, type Household, type Person } from '@/api';
import { firstDayOf, type FirstDay } from '@/lib/firstDay';
import { withCarers } from '@/lib/careContacts';
import type { CareContact } from '@/api/careApi';

/** The key of the household in the device's answers. */
export const HOUSEHOLD_ANSWER = 'household';

/** The household's zone, kept beside the device's answers in localStorage (a short string, read in one tick) so the first screen's week can be asked for before the answer cache has even been opened. Cleared at sign-out with the rest. */
const ZONE_KEY = 'harbour-household-zone';

/** The zone of the household this device last saw, or null. */
export function keptTimeZone(): string | null {
  try {
    return localStorage.getItem(ZONE_KEY);
  } catch {
    return null;
  }
}

/** The household's first day of the week, kept the same way as its zone. */
const WEEK_KEY = 'harbour-household-week-start';

/** The first day of the week of the household this device last saw: Monday when it saw none. */
export function keptFirstDay(): FirstDay {
  try {
    return firstDayOf(localStorage.getItem(WEEK_KEY) ?? undefined);
  } catch {
    return 1;
  }
}

function keepTimeZone(household: Household | null): void {
  try {
    if (household?.timeZone) localStorage.setItem(ZONE_KEY, household.timeZone);
    else localStorage.removeItem(ZONE_KEY);
    if (household?.weekStart === 'sunday') localStorage.setItem(WEEK_KEY, household.weekStart);
    else localStorage.removeItem(WEEK_KEY);
  } catch {
    // Private mode: the next start guesses the zone (and Monday) instead.
  }
}

/** The answer cache is a lazy chunk (it brings Dexie), so the entry chunk stays small. */
const answers = () => import('@/sync/answerCache');

interface HouseholdState {
  household: Household | null;
  isLoading: boolean;
  error: string | null;

  /** Loads the household, then follows the realtime topic until `stop`. Calling it twice follows once. */
  start: () => Promise<void>;
  refresh: () => Promise<void>;
  /** Takes the device's last household, if the store has none yet; true when there was one. */
  hydrate: () => Promise<boolean>;
  /** Stops following and forgets the household (sign-out). */
  stop: () => void;
  /** Takes a household that arrived some other way (setup, realtime). */
  setHousehold: (household: Household) => void;
  /** Takes the contacts that hold care (GET /api/care/contacts) into the people list, as people with the role `contact`. */
  setCarers: (contacts: readonly CareContact[]) => void;
  /** Adds one contact the person has just chosen, so its name is known before the care screens ask again. */
  addCarer: (contact: CareContact) => void;
}

/** The contacts that hold care: the Family-book cards the care names. They are not people of the household and not part of its answer, so they are kept here and put into the list after each answer. */
let carers: CareContact[] = [];

let unsubscribe: (() => Promise<void>) | null = null;
let starting = false;

export const useHouseholdStore = create<HouseholdState>()(
  devtools(
    (set, get) => ({
      household: null,
      isLoading: false,
      error: null,

      setCarers: (contacts) => {
        carers = [...contacts];
        const household = get().household;
        if (household) set({ household: withCarers(household, carers) }, false, 'setCarers');
      },

      addCarer: (contact) => {
        if (carers.some((c) => c.id === contact.id)) return;
        get().setCarers([...carers, contact]);
      },

      setHousehold: (answer) => {
        const household = withCarers(answer, carers);
        set({ household, isLoading: false, error: null }, false, 'setHousehold');
        keepTimeZone(household);
        // A changed household replaces the stored one.
        void answers().then((cache) => cache.putAnswer(HOUSEHOLD_ANSWER, answer)).catch(() => undefined);
      },

      hydrate: async () => {
        if (get().household) return true;
        try {
          const kept = await (await answers()).getAnswer<Household>(HOUSEHOLD_ANSWER);
          if (!kept) return false;
          // The network may have answered while the device was read: it wins.
          if (!get().household) {
            set({ household: withCarers(kept.body, carers), isLoading: false, error: null }, false, 'hydrate');
            keepTimeZone(kept.body);
          }
          return true;
        } catch {
          return false;
        }
      },

      refresh: async () => {
        try {
          get().setHousehold(await getHousehold());
        } catch (error) {
          set({ isLoading: false, error: error instanceof Error ? error.message : 'Could not load the household' }, false, 'refresh/error');
        }
      },

      start: async () => {
        if (unsubscribe || starting) return;
        starting = true;
        set({ isLoading: get().household === null }, false, 'start');
        try {
          await get().refresh();
          unsubscribe = await subscribeHousehold((household) => get().setHousehold(household));
        } catch {
          // Realtime is a nicety: the household still loads, and a reload picks up changes.
        } finally {
          starting = false;
        }
      },

      stop: () => {
        void unsubscribe?.().catch(() => undefined);
        unsubscribe = null;
        void answers().then((cache) => cache.clearAnswers()).catch(() => undefined);
        keepTimeZone(null);
        set({ household: null, isLoading: false, error: null }, false, 'stop');
      },
    }),
    { name: 'HouseholdStore' },
  ),
);

const NO_PEOPLE: Person[] = [];

/** The household's first day of the week: 0 for Sunday, 1 for Monday (also before the household loads, unless this device kept Sunday). */
export function selectFirstDay(state: { household: Household | null }): FirstDay {
  return state.household ? firstDayOf(state.household.weekStart) : keptFirstDay();
}

/** The household's first day of the week, for a screen that draws weeks. */
export function useFirstDay(): FirstDay {
  return useHouseholdStore(selectFirstDay);
}

/** Everyone in the household, or one shared empty list before it loads: a selector that returned a fresh [] each call would make useSyncExternalStore re-render forever ("Maximum update depth exceeded"). */
export function selectPeople(state: { household: Household | null }): Person[] {
  return state.household?.people ?? NO_PEOPLE;
}

/** The person with this id, or undefined. */
export function selectPerson(household: Household | null, id: string | null | undefined): Person | undefined {
  return id ? household?.people.find((person) => person.id === id) : undefined;
}

/** The people who are admins. */
export function selectAdmins(household: Household | null): Person[] {
  return household?.people.filter((person) => person.admin) ?? [];
}

/** Adults who have no sign-in yet and so can be invited (a kid never signs in; a contact is no person of the household). */
export function selectInvitable(household: Household | null): Person[] {
  return household?.people.filter((person) => person.role === 'adult' && !person.hasSignIn) ?? [];
}
