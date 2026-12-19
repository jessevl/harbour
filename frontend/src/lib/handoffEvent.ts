/**
 * @file handoffEvent.ts
 * @description What the event panel says about a drop-off or pick-up of the care plan: who may do it (adults, and contacts of the Family book, who are asked by e-mail), whether a contact has been asked and has not answered (the care day's handoff with the event's legs), and a note when its time is outside the place's opening hours that weekday ("De Berkhof is open 08:00–18:00 on Mondays."). Nothing is blocked; the note only says so. Pure, so the panel and the tests agree.
 * Used by: features/calendar/HandoffFields.
 */
import type { CareDay, CarePlace } from '@/api/careTypes';
import type { Person } from '@/api/types';

const WEEKDAYS = ['Sundays', 'Mondays', 'Tuesdays', 'Wednesdays', 'Thursdays', 'Fridays', 'Saturdays'];

/** "16:45" to minutes after midnight. */
const minutes = (clock: string): number => Number(clock.slice(0, 2)) * 60 + Number(clock.slice(3, 5));

/** 1 is Monday, 7 is Sunday, as the care plan counts. */
function weekdayOf(date: string): number {
  const day = new Date(`${date}T12:00:00Z`).getUTCDay();
  return day === 0 ? 7 : day;
}

/** The people who can do a drop-off or pick-up: adults first, then the contacts that already hold care (more are chosen from the Family book). */
export function handoffPeople(people: readonly Person[]): Person[] {
  return [...people.filter((p) => p.role === 'adult'), ...people.filter((p) => p.role === 'contact')];
}

/** Whether a contact was asked for the event's legs that day and has not answered. */
export function isAsked(day: CareDay | undefined, legs: readonly string[]): boolean {
  return (day?.handoffs ?? []).some((h) => h.state === 'asked' && h.legs.some((leg) => legs.includes(leg)));
}

/** A note when the time (minutes after midnight on `date`) is outside the place's hours that weekday; null inside them or with no hours known. */
export function hoursNote(place: CarePlace | undefined, date: string, from: number, to: number): string | null {
  if (!place) return null;
  const weekday = weekdayOf(date);
  const rows = place.hours.filter((h) => h.weekdays.includes(weekday) && !h.group);
  if (rows.length === 0) return null;
  if (rows.some((h) => minutes(h.from) <= from && to <= minutes(h.to))) return null;
  const open = rows.map((h) => `${h.from}–${h.to}`).join(' and ');
  return `${place.name} is open ${open} on ${WEEKDAYS[weekday % 7] ?? ''}.`;
}
