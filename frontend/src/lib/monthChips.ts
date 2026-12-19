/**
 * @file monthChips.ts
 * @description What a month cell shows, as a pure function: the day's events ranked so a meeting never hides behind a chore (timed events of the person's own and work calendars first, then the other timed ones, then all-day ones, others last), the care drop-offs and pick-ups of the day kept off the chips (the cell marks them with a small care glyph by the day number that opens the day's list, so they never compete with meetings), as many chips as the cell's lines hold, and the rest counted for the "+ N more" popover, which lists everything of the day.
 The count by a day's number (`eventCount`) counts its events only: the care handoffs have their own glyph.
 * Used by: the month view and the phone's month.
 */
import type { CalCollection, Instance } from '@/api/davTypes';

export interface MonthItems {
  /** Chips in order, each an event. */
  chips: Array<{ kind: 'event'; instance: Instance }>;
  /** The day's drop-offs and pick-ups: a glyph by the day number, and in the popover's list. */
  handoffs: Instance[];
  /** Every event of the day in rank order, for the popover. */
  all: Instance[];
  /** How many events (not handoffs) are not on a chip. */
  more: number;
}

/** Lower is shown first. */
export function rank(instance: Instance, collections: ReadonlyMap<string, CalCollection>, me: string | null): number {
  const collection = collections.get(instance.collection);
  const mine = collection?.work === true || (me !== null && collection?.owner === me && !collection.family);
  return (mine ? 0 : 2) + (instance.allDay ? 1 : 0);
}

/** How many events a day has, for the numeral by its number: the care drop-offs and pick-ups are not counted. */
export function eventCount(instances: readonly Pick<Instance, 'handoff'>[]): number {
  return instances.reduce((n, instance) => (instance.handoff ? n : n + 1), 0);
}

/** "1 event", "3 events". */
export function eventWords(count: number): string {
  return `${count} ${count === 1 ? 'event' : 'events'}`;
}

/** `lines` is how many chip lines the cell holds; when events do not all fit, the last line is the "+ N more" button. */
export function monthItems(instances: readonly Instance[], collections: ReadonlyMap<string, CalCollection>, me: string | null, lines: number): MonthItems {
  const handoffs = instances.filter((instance) => instance.handoff);
  const others = instances
    .filter((instance) => !instance.handoff)
    .map((instance, index) => ({ instance, index, rank: rank(instance, collections, me) }))
    .sort((a, b) => a.rank - b.rank || a.instance.start.localeCompare(b.instance.start) || a.index - b.index)
    .map((entry) => entry.instance);
  const units: MonthItems['chips'] = others.map((instance) => ({ kind: 'event', instance }));
  const all = [...others, ...handoffs];
  const room = Math.max(1, lines);
  const chips = units.length <= room ? units : units.slice(0, Math.max(1, room - 1));
  return { chips, handoffs, all, more: others.length - chips.length };
}
