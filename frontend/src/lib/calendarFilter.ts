/**
 * @file calendarFilter.ts
 * @description The People toggles of the pane as pure functions. The toggles are people, not calendars, as in the family calendars Harbour follows (Cozi's "Who", Skylight's profiles): an instance shows when at least one of its lanes is a person who is on. Everyone switches the household's own items, the ones on a Family calendar that are for nobody in particular (bins, market); an event for a named person follows that person, whatever calendar holds it. Work calendars stay a toggle of their own, because they are private. The care week has no toggle: the care plan's bands follow the child's toggle, and its drop-offs and pick-ups are ordinary events that follow the person doing them. Dinners, birthdays and public holidays are shown through the dinner row and the all-day row; the public holidays have a toggle of their own. Also the days an instance covers and the day grouping the views use: an instance is on every day it covers, a trip from Friday 18:00 to Sunday 16:00 on Saturday too, and one that started before the window on the window's first days.
 * Used by: the calendar store and the views.
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import { addDays, clock, dayOf, minutesOf } from '@/lib/calendarDates';

export interface Toggles {
  /** Person ids switched off. */
  hiddenPeople: readonly string[];
  /** The household's own items: on a Family calendar and for nobody in particular. */
  everyone: boolean;
  work: boolean;
  /** The public holidays' quiet chips (calendars.md, Public holidays). */
  holidays: boolean;
  /** The care drop-offs and pick-ups (events of the care plan) in the grids; off leaves them to the Family band's count. */
  handoffs: boolean;
  /** Calendar (collection) ids switched off in the pane's Calendars section; an event shows only when its calendar is on AND the people rule above lets it through. */
  hiddenCalendars: readonly string[];
  /** The Family band under the hours (care and dinners); unset counts as shown. */
  band?: boolean;
  /** Events of a Family calendar; off in the Work view, which keeps the person's own and the work calendars. Unset counts as shown. */
  family?: boolean;
  /** Events of the person's own calendars that are not work (no guests, no video call); off in the Work view. Unset counts as shown. */
  plain?: boolean;
}

export const DEFAULT_TOGGLES: Toggles = { hiddenPeople: [], everyone: true, work: true, holidays: true, handoffs: true, hiddenCalendars: [], band: true };

/** An item of the household as a whole: on a Family calendar and not for anyone in particular. */
export function forEveryone(instance: Instance, collection: CalCollection | undefined): boolean {
  return collection?.family === true && instance.for.length === 0;
}

/** An event of the person's own calendar that is work: a meeting (guests) or a call (video). */
export function isWorkLike(instance: Pick<Instance, 'guests' | 'video'>): boolean {
  return (instance.guests ?? 0) > 0 || (instance.video ?? '') !== '';
}

export function visibleInstances(instances: readonly Instance[], collections: readonly CalCollection[], toggles: Toggles): Instance[] {
  const byId = new Map(collections.map((collection) => [collection.id, collection]));
  const hidden = new Set(toggles.hiddenPeople);
  const off = new Set(toggles.hiddenCalendars ?? []);
  return instances.filter((instance) => {
    if (instance.status === 'cancelled') return false;
    if (off.has(instance.collection)) return false;
    // A window can arrive before the collection list has: an unknown calendar is shown by its lanes.
    const collection = byId.get(instance.collection);
    if (collection && collection.computed !== '') return false;
    if (collection?.work && !toggles.work) return false;
    if (collection?.family && toggles.family === false) return false;
    if (collection && toggles.plain === false && !collection.family && !collection.work && collection.source === 'local' && !isWorkLike(instance)) return false;
    if (forEveryone(instance, collection)) return toggles.everyone;
    return instance.lanes.length === 0 || instance.lanes.some((person) => !hidden.has(person));
  });
}

/** The first and last day an instance covers (both included). An all-day end is exclusive, and so is a timed end at 00:00: an evening to midnight is on its first day only. */
export function daysOf(instance: Pick<Instance, 'start' | 'end' | 'allDay'>): { first: string; last: string } {
  const first = dayOf(instance.start);
  const endDay = dayOf(instance.end);
  const exclusive = instance.allDay || minutesOf(instance.end) === 0;
  const last = exclusive && endDay > first ? addDays(endDay, -1) : endDay > first ? endDay : first;
  return { first, last };
}

/** Instances by the days they cover: a multi-day instance, timed or all-day, is listed on each of its days. */
export function byDay(instances: readonly Instance[], days: readonly string[]): Map<string, Instance[]> {
  const result = new Map<string, Instance[]>(days.map((day) => [day, []]));
  for (const instance of instances) {
    const { first, last } = daysOf(instance);
    for (const day of days) {
      if (day >= first && day <= last) result.get(day)?.push(instance);
    }
  }
  return result;
}

/** Which part of an instance falls on one of its days: all of it (`one`), its start, a whole day between, or its end. An all-day instance is `allDay` on each. */
export type DayPart = 'allDay' | 'one' | 'first' | 'middle' | 'last';

export function partOnDay(instance: Pick<Instance, 'start' | 'end' | 'allDay'>, day: string): DayPart {
  if (instance.allDay) return 'allDay';
  const { first, last } = daysOf(instance);
  if (first === last) return 'one';
  return day <= first ? 'first' : day >= last ? 'last' : 'middle';
}

/** How an instance's time reads on one of its days: "16:45–18:15" on one day, "from 18:00" on the first of several, "until 16:00" on the last, "All day" between them and for an all-day instance. */
export function timeOnDay(instance: Pick<Instance, 'start' | 'end' | 'allDay'>, day: string): string {
  switch (partOnDay(instance, day)) {
    case 'one':
      return `${clock(instance.start)}–${clock(instance.end)}`;
    case 'first':
      return `from ${clock(instance.start)}`;
    case 'last':
      return `until ${clock(instance.end)}`;
    default:
      return 'All day';
  }
}

/** The one-click views: everything, only me (my events and calendars), only work (the work and connected calendars and my own, no family calendar), or whatever the switches say (which a hand change also becomes). */
export type ViewMode = 'everything' | 'mine' | 'work' | 'custom';

/** Which preset the switches amount to: `others` are the people who are not me. Holidays and the calendars list are not part of a preset. */
export function viewMode(toggles: Toggles, others: readonly string[]): ViewMode {
  const hidden = new Set(toggles.hiddenPeople);
  const band = toggles.band !== false;
  const family = toggles.family !== false && toggles.plain !== false;
  if (hidden.size === 0 && toggles.everyone && toggles.handoffs !== false && band && family && toggles.work) return 'everything';
  const onlyMe = others.length === hidden.size && others.every((id) => hidden.has(id));
  if (onlyMe && !toggles.everyone && toggles.handoffs === false && !band && toggles.work) return family ? 'mine' : toggles.family === false && toggles.plain === false ? 'work' : 'custom';
  return 'custom';
}

/** The switches of a preset; Custom leaves them as they are. Mine and Work turn the person's work calendars on and the family's band, dinners, care and Everyone off; Work also leaves out the Family calendars' events. */
export function applyViewMode(toggles: Toggles, mode: ViewMode, others: readonly string[]): Toggles {
  if (mode === 'everything') return { ...toggles, hiddenPeople: [], everyone: true, handoffs: true, band: true, family: true, plain: true, work: true };
  if (mode === 'mine') return { ...toggles, hiddenPeople: [...others], everyone: false, handoffs: false, band: false, work: true, family: true, plain: true };
  if (mode === 'work') return { ...toggles, hiddenPeople: [...others], everyone: false, handoffs: false, band: false, work: true, family: false, plain: false };
  return toggles;
}

/** The `v` key's next view: Everything, Mine, Work, then Everything again (Custom goes to Everything). */
export function nextViewMode(mode: ViewMode): ViewMode {
  return mode === 'everything' ? 'mine' : mode === 'mine' ? 'work' : 'everything';
}
