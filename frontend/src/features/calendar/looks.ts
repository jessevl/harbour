/**
 * @file looks.ts
 * @description How each instance of a window is drawn, worked out once for every view: its kind (yours, open or context) and whether it carries the car-clash mark (it needs the car while another event does, whatever the People toggles show). Also the band a context instance becomes in the all-day row and in Lanes, and the chip an all-day event becomes there and on the phone.
 * Used by: useCalendarData, and through it the time grid, Lanes, the month and the phone list.
 */
import type { ContextMenuItem } from '@frameer/components';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { clock } from '@/lib/calendarDates';
import { dotPeople } from '@/lib/eventPeople';
import { eventKind, type EventKind } from '@/lib/eventKind';
import { carClashes } from '@/lib/freeBusy';
import type { AllDayItem } from '@/ui/AllDayChip';
import type { BandItem } from '@/ui/ContextBand';

/** The line an open event carries in place of its people. */
export const WHO = 'Who?';

export interface Look {
  kind: EventKind;
  /** It needs the car while another event does. */
  clash: boolean;
}

export type Looks = ReadonlyMap<string, Look>;

const YOURS: Look = { kind: 'yours', clash: false };

/** The look of every instance of the window, from all of its instances (also those the toggles hide, for the car). */
export function eventLooks(instances: readonly Instance[], collections: readonly CalCollection[], me: string | null): Map<string, Look> {
  const byId = new Map(collections.map((collection) => [collection.id, collection]));
  const clashes = carClashes(instances);
  return new Map(instances.map((instance) => [instance.key, { kind: eventKind(instance, byId.get(instance.collection), me), clash: clashes.has(instance.key) }]));
}

/** An instance's look; an instance the looks do not know (drawn before they were worked out) is yours. */
export function lookOf(looks: Looks | undefined, key: string): Look {
  return looks?.get(key) ?? YOURS;
}

/** A context instance as a band: "09:00–10:30 · Busy", or its title alone when it is all day. */
export function contextBand(instance: Instance): BandItem {
  return { key: instance.key, label: instance.allDay ? instance.summary : `${clock(instance.start)}–${clock(instance.end)} · ${instance.summary}` };
}

/** An all-day event as the all-day row draws it: in its colour (gray with "Who?" when open), with the dots and the car mark. */
export function allDayItem(instance: Instance, look: Look, people: readonly Person[], onOpen: () => void, menu: (() => ContextMenuItem[]) | undefined): AllDayItem {
  const open = look.kind === 'open';
  return { key: instance.key, label: open ? `${instance.summary} · ${WHO}` : instance.summary, onOpen, menu, hue: open ? 'gray' : instance.hue, dots: open ? [] : dotPeople(instance, people), car: instance.car, clash: look.clash };
}
