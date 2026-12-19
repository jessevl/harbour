/**
 * @file agenda.ts
 * @description What the Agenda lists (the seed's list view): the days of a window that have something on, each with its events (every day an event covers, as calendarFilter's byDay has it: all-day first, then by time), its public holidays, its birthdays, its planned dinner and the care lines of the children shown; and a run of days with nothing on folded into one "Nothing on" row. A day counts as on for any of those, so a day with only a planned dinner stays. Pure, so the view and the tests agree.
 * Used by: features/calendar/AgendaView; hitInstance by the palette search.
 */
import type { EventHit } from '@/api/calendarSearchApi';
import type { Birthday, Holiday, Instance, Meal } from '@/api/davTypes';
import { daysBetween, daysFrom } from '@/lib/calendarDates';
import { byDay } from '@/lib/calendarFilter';

export interface AgendaDay<C> {
  kind: 'day';
  date: string;
  events: Instance[];
  holidays: Holiday[];
  birthdays: Birthday[];
  /** The planned dinner; a day with no dinner has none (the Agenda does not ask for one). */
  meal: Meal | null;
  care: readonly C[];
}

/** A run of days with nothing on, first to last (both included). */
export interface AgendaQuiet {
  kind: 'quiet';
  from: string;
  to: string;
  days: number;
}

export type AgendaRow<C> = AgendaDay<C> | AgendaQuiet;

export interface AgendaInput<C> {
  /** The first day and the day after the last, as the window gives them. */
  from: string;
  to: string;
  instances: readonly Instance[];
  birthdays: readonly Birthday[];
  /** The public holidays shown; none when left out. */
  holidays?: readonly Holiday[];
  meals: readonly Meal[];
  care: ReadonlyMap<string, readonly C[]>;
}

/** Whether a dinner is planned (a dish, anyone, or no cooking); an empty record is not. */
export function planned(meal: Meal | undefined): meal is Meal {
  return meal !== undefined && (meal.dish !== '' || meal.anyone || meal.noCooking);
}

/** All-day first, then by start. */
function inDayOrder(a: Instance, b: Instance): number {
  if (a.allDay !== b.allDay) return a.allDay ? -1 : 1;
  return a.start.localeCompare(b.start) || a.summary.localeCompare(b.summary);
}

/** The days of [from, to) that have something on, and the runs between them that do not. */
export function buildAgenda<C>(input: AgendaInput<C>): AgendaRow<C>[] {
  const dates = daysFrom(input.from, Math.max(0, daysBetween(input.from, input.to)));
  // A multi-day event, all-day or timed, is listed on each of its days, also when it started before the window.
  const events = byDay(input.instances, dates);
  const rows: AgendaRow<C>[] = [];
  let quiet: AgendaQuiet | null = null;
  for (const date of dates) {
    const day: AgendaDay<C> = {
      kind: 'day',
      date,
      events: (events.get(date) ?? []).sort(inDayOrder),
      holidays: (input.holidays ?? []).filter((h) => h.date === date),
      birthdays: input.birthdays.filter((b) => b.date === date),
      meal: input.meals.find((m) => m.date === date && planned(m)) ?? null,
      care: input.care.get(date) ?? [],
    };
    if (day.events.length + day.holidays.length + day.birthdays.length + day.care.length === 0 && day.meal === null) {
      if (quiet) {
        quiet.to = date;
        quiet.days += 1;
      } else {
        quiet = { kind: 'quiet', from: date, to: date, days: 1 };
        rows.push(quiet);
      }
      continue;
    }
    quiet = null;
    rows.push(day);
  }
  return rows;
}

/** The instance a hit stands for: the next, or the last of a past one. */
export function hitInstance(hit: EventHit): Instance | null {
  return hit.next ?? hit.last;
}

