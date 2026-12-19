/**
 * @file eventPeople.ts
 * @description Who an event is for, as the calendar draws it. The colour rule is the server's (calendar/instances.go, hueOf): an event for one person takes that person's colour, an event for two or more is gray and shows a dot per person, an event for nobody takes its personal calendar's colour, or gray on a Family calendar. Also who the For choices list (the same in the menu and the panels), the people to show as dots, and the words for them ("for Tim and Jelle") that a block's accessible name carries.
 * Used by: the optimistic create and patch (features/calendar/actions.ts), the blocks and chips of every calendar view, the event menu and the panels' For rows.
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';

/** The words for the car mark and its checkbox. */
export const NEEDS_THE_CAR = 'Needs the car';

/** The name of the car-clash mark: another event needs the car at the same time. */
export const CAR_CLASH = 'Needs the car, and so does another event then';

/** Whom For offers, the same in the event menu and every panel: the adults and the kids, in household order, and anyone else the event is already for (a contact who holds care stays shown, so it can be taken off). */
export function forChoices(people: readonly Person[], selected: readonly string[]): Person[] {
  return people.filter((p) => p.role === 'adult' || p.role === 'kid' || selected.includes(p.id));
}

/** The colour a new event gets before the server answers; the same rule as the server's. */
export function eventHue(forIds: readonly string[], people: readonly Person[], collection: Pick<CalCollection, 'owner' | 'hue'>): Instance['hue'] {
  if (forIds.length > 1) return 'gray';
  const only = forIds.length === 1 ? people.find((person) => person.id === forIds[0]) : undefined;
  if (only) return only.hue;
  return collection.owner === '' ? 'gray' : collection.hue;
}

/** The lanes an event sits in (Lanes view): the people it names, else the owner of a personal calendar, else everyone; the server's rule (calendar/instances.go). */
export function eventLanes(forIds: readonly string[], people: readonly Person[], collection: Pick<CalCollection, 'owner'>): string[] {
  if (forIds.length > 0) return [...forIds];
  return collection.owner ? [collection.owner] : people.map((person) => person.id);
}

/** The people an event shows as dots: all of them, in the order the event names them, only when it is for two or more. Unknown ids are left out. */
export function dotPeople(instance: Pick<Instance, 'for'>, people: readonly Person[]): Person[] {
  if (instance.for.length < 2) return [];
  const byId = new Map(people.map((person) => [person.id, person]));
  return instance.for.flatMap((id) => byId.get(id) ?? []);
}

/** "for Tim", "for Tim and Jelle", "for Tim, Jelle and Nina"; empty for nobody. */
export function forWords(names: readonly string[]): string {
  if (names.length === 0) return '';
  if (names.length === 1) return `for ${names[0]}`;
  return `for ${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}
