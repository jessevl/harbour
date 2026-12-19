/**
 * @file printSheet.ts
 * @description What a printed week or month holds, as pure functions: for each day of the window its public holidays, birthdays and events, all-day ones first and then by time, each with its time ("08:30–09:15", "All day", "from 18:00" on the first of several days), its title, and the initials of the people it is for (an event for nobody takes the calendar owner's, when it is one person's). No colour, no chrome: it prints in black on paper.
 * Used by: the calendar's print sheet (PrintSheet).
 */
import type { Birthday, Holiday, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import type { CalendarView } from '@/stores/calendarStore';
import { dayOf } from '@/lib/calendarDates';
import { byDay, timeOnDay } from '@/lib/calendarFilter';

export interface PrintItem {
  key: string;
  time: string;
  title: string;
  /** "J M" style initials of the people it is for; empty for the household. */
  who: string;
  allDay: boolean;
}

export interface PrintDay {
  day: string;
  holidays: string[];
  birthdays: string[];
  items: PrintItem[];
}

function initialsOf(instance: Instance, people: readonly Person[]): string {
  const ids = instance.for.length > 0 ? instance.for : instance.lanes.length === 1 ? instance.lanes : [];
  const byId = new Map(people.map((p) => [p.id, p]));
  return ids.flatMap((id) => byId.get(id)?.initial ?? []).join(' ');
}

export function printDays(days: readonly string[], instances: readonly Instance[], people: readonly Person[], holidays: readonly Holiday[], birthdays: readonly Birthday[]): PrintDay[] {
  const grouped = byDay(instances, days);
  return days.map((day) => {
    const items = (grouped.get(day) ?? [])
      .slice()
      .sort((a, b) => Number(b.allDay) - Number(a.allDay) || a.start.localeCompare(b.start))
      .map((i): PrintItem => ({ key: i.key, time: timeOnDay(i, day), title: i.summary, who: initialsOf(i, people), allDay: i.allDay || dayOf(i.start) < day }));
    return {
      day,
      holidays: holidays.filter((h) => h.date === day).map((h) => h.name),
      birthdays: birthdays.filter((b) => b.date === day).map((b) => (b.turns ? `${b.shortName || b.name} turns ${b.turns}` : (b.shortName || b.name))),
      items,
    };
  });
}

/** The Print item's words for a view: the week for Week and Lanes, the month for Month and Year, nothing for the others. */
export function printLabel(view: CalendarView): string | null {
  if (view === 'week' || view === 'lanes') return 'Print the week';
  if (view === 'month' || view === 'year') return 'Print the month';
  return null;
}
