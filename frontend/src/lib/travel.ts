/**
 * @file travel.ts
 * @description Travel time before an event as pure functions: the choices the panel offers (none, 15, 30, 45 minutes, 1 h, 1 h 30), their words ("45 min", "1 h 30"), when to leave ("Leave 08:10" for an event at 08:55 with 45 minutes of travel), and the lead-in's span on a day (a start at 00:10 with 30 minutes of travel leads in from the previous evening, but a day's column only draws its own part).
 * Used by: the event panels, the time grid's hatched lead-in and the free and busy stretches.
 */
import type { Instance } from '@/api/davTypes';
import { addDays, dayOf, minutesOf } from '@/lib/calendarDates';
export const TRAVEL_CHOICES = [0, 15, 30, 45, 60, 90] as const;

/** "None", "15 min", "1 h", "1 h 30"; any other number of minutes in the same shape. */
export function travelLabel(minutes: number): string {
  if (minutes <= 0) return 'None';
  if (minutes < 60) return `${minutes} min`;
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return m === 0 ? `${h} h` : `${h} h ${m}`;
}

/** Minutes after midnight of "HH:MM". */
function minutesOfClock(hhmm: string): number {
  return Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5));
}

/** "Leave 08:10": the start's clock (HH:MM) minus the travel; "Leave 23:40 the evening before" when that is before midnight; null for no travel. */
export function leaveWords(start: string, minutes: number): string | null {
  if (minutes <= 0 || start === '') return null;
  const at = minutesOfClock(start) - minutes;
  const wrapped = ((at % 1440) + 1440) % 1440;
  const clock = `${String(Math.floor(wrapped / 60)).padStart(2, '0')}:${String(wrapped % 60).padStart(2, '0')}`;
  return at < 0 ? `Leave ${clock} the day before` : `Leave ${clock}`;
}

/** The part of the lead-in that falls on the start's own day, in minutes after midnight: [from, start). Null for no travel or a start at midnight. */
export function leadIn(startMinutes: number, travel: number): [number, number] | null {
  if (travel <= 0 || startMinutes <= 0) return null;
  return [Math.max(0, startMinutes - travel), startMinutes];
}

/** The part of the lead-in that falls on the day before the start's own day, in minutes after midnight: [from, 24:00). Null when the travel fits after midnight. */
export function leadOver(startMinutes: number, travel: number): [number, number] | null {
  const over = travel - startMinutes;
  return travel <= 0 || over <= 0 ? null : [1440 - over, 1440];
}

/** The timed instances of the day after `day` whose travel begins before midnight, so this day's column carries the end of it. */
export function leadsInto(instances: readonly Instance[], day: string): Instance[] {
  const next = addDays(day, 1);
  return instances.filter((instance) => !instance.allDay && instance.status !== 'cancelled' && dayOf(instance.start) === next && leadOver(minutesOf(instance.start), instance.travel ?? 0) !== null);
}
