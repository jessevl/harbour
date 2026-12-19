/**
 * @file useCalendarData.ts
 * @description What the calendar views read, derived in one place from the store and the household: the people, the signed-in person, the instances the People toggles let through, every instance of the window for planning (free and busy, the car), how each is drawn (its kind and the car-clash mark), the status line counted on the device, the public holidays the Public holidays toggle lets through, the days of the window, and whether the signed-in person may plan dinners (adults). Pure derivations are memoized on the answer, so a render does the work once; today comes from the store's clock, which ticks each minute, so the now line moves and today turns at midnight without the answer's work being done again.
 * Used by: the calendar page, the pane and the phone's Calendar tab.
 */
import { useMemo } from 'react';
import type { Birthday, CalCollection, Holiday, Instance, Meal, RangeAnswer, WindowStatus } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { daysBetween, daysFrom } from '@/lib/calendarDates';
import { visibleInstances, type Toggles } from '@/lib/calendarFilter';
import { useAuthStore } from '@/stores/authStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { eventLooks, type Looks } from './looks';
import { computeStatus } from './status';

export interface CalendarData {
  people: readonly Person[];
  me: string | null;
  tz: string;
  from: string;
  to: string;
  days: string[];
  /** What the views draw: the instances the People toggles let through, without the care handoffs when the Show care handoffs switch is off. */
  instances: Instance[];
  /** Every instance the toggles let through, handoffs included (the status line's open handoffs are counted from it). */
  toggled: Instance[];
  /** The care handoffs the switch keeps off the grid; the Family band counts the open ones. */
  hiddenHandoffs: Instance[];
  /** Every instance of the window, whatever the toggles show: what free and busy and the car look at. */
  planning: readonly Instance[];
  looks: Looks;
  meals: Meal[];
  birthdays: Birthday[];
  /** The public holidays of the window, empty while the Public holidays toggle is off. */
  holidays: Holiday[];
  collections: readonly CalCollection[];
  status: WindowStatus | null;
  today: { date: string; minutes: number };
  canEditMeals: boolean;
  loaded: boolean;
}

const NONE: readonly Person[] = [];
const NO_INSTANCES: readonly Instance[] = [];

/** What the views read from one answer, before today is added: pure, so the tablet's week (WeekSlide) derives the same from the weeks either side. */
export function deriveCalendarData(answer: RangeAnswer | null, collections: readonly CalCollection[], toggles: Toggles, tz: string, people: readonly Person[], me: string | null): Omit<CalendarData, 'today'> {
  const from = answer?.from ?? '';
  const to = answer?.to ?? '';
  const birthdaysOff = toggles.family === false || collections.some((c) => c.computed === 'birthdays' && (toggles.hiddenCalendars ?? []).includes(c.id));
  const toggled = answer ? visibleInstances(answer.instances, collections, toggles) : [];
  const showHandoffs = toggles.handoffs !== false;
  const instances = showHandoffs ? toggled : toggled.filter((i) => !i.handoff);
  const hiddenHandoffs = showHandoffs ? [] : toggled.filter((i) => i.handoff);
  const computed = new Set(collections.filter((c) => c.computed !== '').map((c) => c.id));
  const status = answer ? computeStatus(toggled, answer.meals, from, to, computed) : null;
  return {
    people,
    me,
    tz,
    from,
    to,
    days: answer ? daysFrom(from, daysBetween(from, to)) : [],
    instances,
    toggled,
    hiddenHandoffs,
    planning: answer?.instances ?? NO_INSTANCES,
    looks: eventLooks(answer?.instances ?? NO_INSTANCES, collections, me),
    meals: answer?.meals ?? [],
    birthdays: birthdaysOff ? [] : (answer?.birthdays ?? []),
    holidays: toggles.holidays !== false ? (answer?.holidays ?? []) : [],
    collections,
    status,
    canEditMeals: people.find((p) => p.id === me)?.role === 'adult',
    loaded: answer !== null,
  };
}

export function useCalendarData(): CalendarData {
  const answer = useCalendarStore((s) => s.answer);
  const collections = useCalendarStore((s) => s.collections);
  const toggles = useCalendarStore((s) => s.toggles);
  const tz = useCalendarStore((s) => s.tz);
  const now = useCalendarStore((s) => s.now);
  const household = useHouseholdStore((s) => s.household);
  const me = useAuthStore((s) => s.me?.id ?? null);
  const people = household?.people ?? NONE;

  const base = useMemo(() => deriveCalendarData(answer, collections, toggles, tz, people, me), [answer, collections, toggles, tz, people, me]);
  return useMemo(() => ({ ...base, today: now }), [base, now]);
}
