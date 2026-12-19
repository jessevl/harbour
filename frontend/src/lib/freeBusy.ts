/**
 * @file freeBusy.ts
 * @description Free and busy when planning, as pure functions over the instances of a window: the stretches of a day that keep a person busy (every calendar of theirs the viewer sees, their work calendar included, whatever the People toggles show), titled only where the viewer may read titles; and the car: who else needs it while an event does, every pair of overlapping events that both need it, and the words for a clash ("Mila also needs the car 08:30–10:00"). Nothing is blocked; these only say so.
 * Used by: the free-and-busy section of the event panels, the time grid while a block is carried, and the calendar's looks (the clash mark).
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addDays, clock, dayOf, minutesOf } from '@/lib/calendarDates';
import { daysOf, forEveryone } from '@/lib/calendarFilter';
import { leadIn, leadOver } from '@/lib/travel';

/** A busy stretch of one day, in minutes after midnight. */
export interface Stretch {
  key: string;
  from: number;
  to: number;
  /** The event's title, or "Busy" where the viewer may not see titles. */
  label: string;
}

const DAY = 1440;

/** Whether an instance takes its people's time at all: not cancelled and not marked free (the server already answers an all-day event without TRANSP as free; an OPAQUE one busies its whole days). */
function takesTime(instance: Instance): boolean {
  return instance.status !== 'cancelled' && instance.transp !== 'transparent';
}

/** The minutes of `day` an instance covers, or null when it does not touch the day. */
function onDay(instance: Pick<Instance, 'start' | 'end' | 'allDay'>, day: string): [number, number] | null {
  if (instance.allDay) {
    const { first, last } = daysOf(instance);
    return day >= first && day <= last ? [0, DAY] : null;
  }
  const first = dayOf(instance.start);
  const last = dayOf(instance.end);
  if (first > day || last < day || (last === day && minutesOf(instance.end) === 0 && first < day)) return null;
  const from = first < day ? 0 : minutesOf(instance.start);
  const to = last > day ? DAY : minutesOf(instance.end);
  return to > from ? [from, to] : null;
}

/**
 * What keeps `person` busy on `day`: the timed instances in their lanes, other than the household's own items for
 * nobody in particular and the event being planned (`exclude`, its key). Sorted by start.
 */
export function busyOn(instances: readonly Instance[], collections: readonly CalCollection[], person: string, day: string, exclude: string | null = null): Stretch[] {
  const byId = new Map(collections.map((collection) => [collection.id, collection]));
  const out: Stretch[] = [];
  for (const instance of instances) {
    if (instance.key === exclude || !takesTime(instance) || !instance.lanes.includes(person)) continue;
    if (forEveryone(instance, byId.get(instance.collection))) continue;
    const span = onDay(instance, day);
    // Travel that began the evening before keeps its people busy to midnight, too.
    if (!span && !instance.allDay && dayOf(instance.start) === addDays(day, 1)) {
      const over = leadOver(minutesOf(instance.start), instance.travel ?? 0);
      if (over) out.push({ key: instance.key, from: over[0], to: over[1], label: instance.level === 'titles' || instance.level === 'everything' ? instance.summary : 'Busy' });
    }
    if (!span) continue;
    const titled = instance.level === 'titles' || instance.level === 'everything';
    // Travel before the event keeps its people busy too, on the day the event starts.
    const lead = !instance.allDay && dayOf(instance.start) === day ? (leadIn(span[0], instance.travel ?? 0)?.[0] ?? span[0]) : span[0];
    out.push({ key: instance.key, from: lead, to: span[1], label: titled ? instance.summary : 'Busy' });
  }
  return out.sort((a, b) => a.from - b.from || a.to - b.to);
}

/** The stretches that overlap [from, to). */
export function overlapping(stretches: readonly Stretch[], from: number, to: number): Stretch[] {
  return stretches.filter((stretch) => stretch.from < to && from < stretch.to);
}

/** Another event that needs the car at the same time. */
export interface CarUse {
  key: string;
  start: string;
  end: string;
  allDay: boolean;
  summary: string;
  /** Whose it is: the people it is for, else the one person whose lane it is in. */
  people: string[];
}

function carUse(instance: Instance): CarUse {
  const people = instance.for.length > 0 ? instance.for : instance.lanes.length === 1 ? instance.lanes : [];
  return { key: instance.key, start: instance.start, end: instance.end, allDay: instance.allDay, summary: instance.summary, people: [...people] };
}

const instant = (value: string) => Date.parse(value);

/** The events other than `exclude` that need the car during [start, end) (RFC 3339 instants). */
export function carUsesDuring(instances: readonly Instance[], start: string, end: string, exclude: string | null = null): CarUse[] {
  const from = instant(start);
  const to = instant(end);
  return instances
    .filter((instance) => instance.car && instance.status !== 'cancelled' && instance.key !== exclude && instant(instance.start) < to && from < instant(instance.end))
    .map(carUse)
    .sort((a, b) => instant(a.start) - instant(b.start));
}

/** Every event that needs the car while another one does, with the others. Events without a clash are left out. */
export function carClashes(instances: readonly Instance[]): Map<string, CarUse[]> {
  const cars = instances.filter((instance) => instance.car && instance.status !== 'cancelled');
  const out = new Map<string, CarUse[]>();
  for (const instance of cars) {
    const others = carUsesDuring(cars, instance.start, instance.end, instance.key);
    if (others.length > 0) out.set(instance.key, others);
  }
  return out;
}

function names(ids: readonly string[], people: readonly Person[]): string[] {
  return ids.flatMap((id) => people.find((person) => person.id === id)?.name ?? []);
}

/** "Mila also needs the car 08:30–10:00", "Jelle and Mila also need the car all day", "“Market” also needs the car 10:00–11:00". */
export function carClashWords(use: CarUse, people: readonly Person[]): string {
  const who = names(use.people, people);
  const when = use.allDay ? 'all day' : `${clock(use.start)}–${clock(use.end)}`;
  if (who.length === 0) return `“${use.summary}” also needs the car ${when}`;
  const subject = who.length === 1 ? (who[0] ?? '') : `${who.slice(0, -1).join(', ')} and ${who[who.length - 1] ?? ''}`;
  return `${subject} also ${who.length === 1 ? 'needs' : 'need'} the car ${when}`;
}

/** "09:00–10:30" for minutes after midnight. */
export function stretchWords(from: number, to: number): string {
  const hhmm = (minutes: number) => `${String(Math.floor(minutes / 60) % 24).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
  return `${hhmm(from)}–${to >= DAY ? '24:00' : hhmm(to)}`;
}

/** The events other than `exclude` that need the car during [from, to) minutes of `day`: what planning an event at that time checks. */
export function carUsesOn(instances: readonly Instance[], day: string, from: number, to: number, exclude: string | null = null): CarUse[] {
  return instances
    .filter((instance) => {
      if (!instance.car || instance.status === 'cancelled' || instance.key === exclude) return false;
      const span = onDay(instance, day);
      return span !== null && span[0] < to && from < span[1];
    })
    .map(carUse)
    .sort((a, b) => instant(a.start) - instant(b.start));
}
