/**
 * @file phoneDay.ts
 * @description What the phone's Calendar tab lists for the chosen day: the day itself (the one picked in the strip while it is in the week shown, else today when the week holds it, else the week's first day), its all-day events, its timed events (an event over several days on each of them), its public holidays and its birthdays, and whether it has nothing at all, which is the only time the list says "Nothing on this day.". Pure, so the tab and the tests agree.
 * `dayShape` adds the shape of the day to the timed list: which events are over (dimmed), and where the slim "now" line goes between the past and the coming ones (only on today). `ownersOf` names the people whose colour and initial a row carries.
 * Used by: PhoneCalendar.
 */
import type { Birthday, Holiday, Instance } from '@/api/davTypes';
import { holidaysOn } from '@/lib/holidays';
import { byDay } from '@/lib/calendarFilter';
import { dayOf, minutesOf } from '@/lib/calendarDates';
import type { Person } from '@/api/types';

export interface PhoneDay {
  day: string;
  allDay: Instance[];
  timed: Instance[];
  birthdays: Birthday[];
  holidays: Holiday[];
  nothing: boolean;
}

export function phoneDay(instances: readonly Instance[], birthdays: readonly Birthday[], days: readonly string[], today: string, picked: string | null, fallback: string, holidays: readonly Holiday[] = []): PhoneDay {
  const day = picked && days.includes(picked) ? picked : days.includes(today) ? today : (days[0] ?? fallback);
  const onDay = byDay(instances, [day]).get(day) ?? [];
  const allDay = onDay.filter((i) => i.allDay);
  const timed = onDay.filter((i) => !i.allDay);
  const ofDay = birthdays.filter((b) => b.date === day);
  const holidaysOfDay = holidaysOn(day, holidays);
  return { day, allDay, timed, birthdays: ofDay, holidays: holidaysOfDay, nothing: allDay.length + timed.length + ofDay.length + holidaysOfDay.length === 0 };
}

/** The minutes of `day` an instance covers: [from, to). A later day of a trip starts at midnight, an earlier one ends at 24:00. */
export function minutesOnDay(instance: Pick<Instance, 'start' | 'end'>, day: string): { from: number; to: number } {
  const from = dayOf(instance.start) < day ? 0 : minutesOf(instance.start);
  const to = dayOf(instance.end) > day ? 1440 : minutesOf(instance.end);
  return { from, to: Math.max(to, from) };
}

export interface DayRow {
  instance: Instance;
  /** The event is over: dimmed. */
  past: boolean;
}

export interface DayShape {
  rows: DayRow[];
  /** The now line sits before this row (rows.length: after all of them); null when the day is not today or has no timed events. */
  nowAt: number | null;
}

/** The rows of a day in time order, with the ones that are over marked and the place of the now line: before the first event that has not started yet. A running event is not dimmed and sits above the line. */
export function dayShape(timed: readonly Instance[], day: string, today: string, nowMinutes: number): DayShape {
  const ordered = [...timed].sort((a, b) => minutesOnDay(a, day).from - minutesOnDay(b, day).from || a.key.localeCompare(b.key));
  if (day !== today) return { rows: ordered.map((instance) => ({ instance, past: day < today })), nowAt: null };
  const rows = ordered.map((instance) => ({ instance, past: minutesOnDay(instance, day).to <= nowMinutes }));
  if (rows.length === 0) return { rows, nowAt: null };
  const next = ordered.findIndex((instance) => minutesOnDay(instance, day).from > nowMinutes);
  return { rows, nowAt: next === -1 ? rows.length : next };
}

/** Whose colour and initial a row carries: the people it is for, else the owner of its calendar's lane; nobody for the household's own items. */
export function ownersOf(instance: Pick<Instance, 'for' | 'lanes'>, people: readonly Person[]): Person[] {
  const ids = instance.for.length > 0 ? instance.for : instance.lanes.length === 1 ? instance.lanes : [];
  return ids.flatMap((id) => people.find((p) => p.id === id) ?? []);
}

/** How many dots a day's chip in the week strip shows (0 to 3): the events count one each and the care handoffs lightly (four of them are one dot), so a day of pick-ups alone is not as full as a day of meetings. A day with something has at least one. Handoffs the Show care handoffs switch hides are not in `instances`. */
export function stripDots(instances: readonly Pick<Instance, 'handoff'>[]): number {
  const handoffs = instances.filter((i) => i.handoff).length;
  const load = instances.length - handoffs + handoffs * 0.25;
  return load === 0 ? 0 : Math.min(3, Math.max(1, Math.round(load)));
}

/** A day's rows with the care handoffs of one kind (all the drop-offs, all the pick-ups) gathered into one entry at the place of the first of them. */
export type DayItem = { kind: 'row'; row: DayRow; at: number } | { kind: 'handoffs'; handoff: 'drop' | 'pick'; rows: DayRow[]; at: number };

export function groupHandoffs(rows: readonly DayRow[]): DayItem[] {
  const groups = new Map<'drop' | 'pick', Extract<DayItem, { kind: 'handoffs' }>>();
  const items: DayItem[] = [];
  rows.forEach((row, at) => {
    const kind = row.instance.handoff;
    if (!kind) {
      items.push({ kind: 'row', row, at });
      return;
    }
    const group = groups.get(kind);
    if (group) group.rows.push(row);
    else {
      const made: Extract<DayItem, { kind: 'handoffs' }> = { kind: 'handoffs', handoff: kind, rows: [row], at };
      groups.set(kind, made);
      items.push(made);
    }
  });
  // One handoff alone is an ordinary row.
  return items.map((item) => (item.kind === 'handoffs' && item.rows.length === 1 && item.rows[0] ? { kind: 'row', row: item.rows[0], at: item.at } : item));
}

/** The children a handoff is for (the care plan's, else the people it names), by id, in the order met. */
export function handoffPeople(instance: Pick<Instance, 'plan' | 'for'>): string[] {
  return instance.plan?.children && instance.plan.children.length > 0 ? instance.plan.children : instance.for;
}
