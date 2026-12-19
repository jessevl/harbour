/**
 * @file status.ts
 * @description The status line under the week: "23 events · 6 of 7 dinners planned". Counted on the device with the definitions of docs/api/calendars.md, so the People toggles change it: events are instances not cancelled, in calendar collections other than the computed ones, all-day included, drop-offs and pick-ups left out (they are named on their own); a dinner is planned when its day has a dish, "anyone" or "no cooking". Both this and the server are tested against the seed week.
 * Used by: the calendar page and the tests that pin the seed's counts.
 */
import type { Instance, Meal, WindowStatus } from '@/api/davTypes';
import { daysBetween } from '@/lib/calendarDates';

export function computeStatus(instances: readonly Instance[], meals: readonly Meal[], from: string, to: string, computedCollections: ReadonlySet<string>): WindowStatus {
  let events = 0;
  for (const instance of instances) {
    // Drop-offs and pick-ups are named on their own (openHandoffs), not counted as events.
    if (instance.status === 'cancelled' || instance.handoff || computedCollections.has(instance.collection)) continue;
    events += 1;
  }
  const planned = meals.filter((meal) => meal.date >= from && meal.date < to && (meal.dish !== '' || meal.anyone || meal.noCooking)).length;
  return { events, dinners: { days: daysBetween(from, to), planned } };
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** The two parts of the line, in order. */
export function statusParts(status: WindowStatus): string[] {
  const { events, dinners } = status;
  return [
    plural(events, 'event', 'events'),
    `${dinners.planned} of ${dinners.days} ${dinners.days === 1 ? 'dinner' : 'dinners'} planned`,
  ];
}

/** "1 pick-up without a person", "1 drop-off and 2 pick-ups without a person": the open drop-offs and pick-ups of the window, with the first of them to go to; null when every one has a person. */
export function openHandoffs(instances: readonly Instance[]): { text: string; first: string } | null {
  const open = instances.filter((i) => i.open === true && (i.handoff === 'drop' || i.handoff === 'pick') && i.status !== 'cancelled').sort((a, b) => a.start.localeCompare(b.start));
  const first = open[0];
  if (!first) return null;
  const drops = open.filter((i) => i.handoff === 'drop').length;
  const picks = open.length - drops;
  const parts = [drops > 0 ? plural(drops, 'drop-off', 'drop-offs') : '', picks > 0 ? plural(picks, 'pick-up', 'pick-ups') : ''].filter(Boolean);
  return { text: `${parts.join(' and ')} without a person`, first: first.key };
}
