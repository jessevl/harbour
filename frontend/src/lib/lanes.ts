/**
 * @file lanes.ts
 * @description Which rows Lanes draws and what each holds. Everyone is the household's own items (on a Family calendar and for nobody, calendarFilter's `forEveryone`); an event for people sits in the lane of each of them (an event for an adult and a contact in both); a personal event for nobody in its owner's lane. Adults and kids always have a lane, contacts who hold care one while they have something that week, and a person switched off in the People toggles has none. An event none of whose people has a lane (a person unknown to the household) falls back to Everyone, so nothing shown elsewhere goes missing here. Pure, so the view and the tests agree.
 * Used by: features/calendar/LanesView.
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { forEveryone, type Toggles } from '@/lib/calendarFilter';

export const EVERYONE_LANE = 'everyone';

export interface Lane {
  id: string;
  label: string;
  person?: Person;
}

export interface Lanes {
  lanes: Lane[];
  /** The instances of each lane, by lane id. */
  items: Map<string, Instance[]>;
}

const household = (person: Person) => person.role === 'adult' || person.role === 'kid';

export function laneRows(people: readonly Person[], instances: readonly Instance[], collections: readonly CalCollection[], toggles: Pick<Toggles, 'hiddenPeople' | 'everyone'>): Lanes {
  const byId = new Map(collections.map((collection) => [collection.id, collection]));
  const hidden = new Set(toggles.hiddenPeople);
  const shown = new Set(people.filter((person) => !hidden.has(person.id)).map((person) => person.id));
  const items = new Map<string, Instance[]>();
  const add = (lane: string, instance: Instance) => items.set(lane, [...(items.get(lane) ?? []), instance]);
  for (const instance of instances) {
    if (forEveryone(instance, byId.get(instance.collection))) {
      add(EVERYONE_LANE, instance);
      continue;
    }
    const own = instance.lanes.filter((id) => shown.has(id));
    if (own.length === 0) add(EVERYONE_LANE, instance);
    for (const id of own) add(id, instance);
  }
  const visible = people.filter((person) => shown.has(person.id));
  const lanes: Lane[] = [
    ...visible.filter(household),
    // A contact who holds care has a lane only in a week they have something.
    ...visible.filter((person) => !household(person) && items.has(person.id)),
  ].map((person) => ({ id: person.id, label: person.name, person }));
  if (toggles.everyone || items.has(EVERYONE_LANE)) lanes.push({ id: EVERYONE_LANE, label: 'Everyone' });
  return { lanes, items };
}
