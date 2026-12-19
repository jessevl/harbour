/**
 * @file actions.ts
 * @description What a person does in the calendar, as functions over the sync layer's operations: create an event from the fields a form or a typed line gave (picking the calendar, the lanes and the hue the temporary block needs, by the same colour rule as the server). The views call these; the operations queue the writes.
 * Used by: the drag popover, the typed-entry card, the event panel and the phone's day list.
 */
import { calendarChoice } from '@/lib/calendarDefault';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import type { CalCollection, EntryBody, EventFields } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { eventHue, eventLanes } from '@/lib/eventPeople';
import { queueCreate } from '@/sync/dav/operations';
import { collectionFor } from './entry';

export interface CreateRequest {
  event: EventFields;
  collections: readonly CalCollection[];
  people: readonly Person[];
  me: string;
  /** Which calendar the line named; a form without a choice follows the one rule (calendarDefault.ts). */
  calendar?: 'family' | 'personal';
  /** Set for a typed line: the server parses the text again. */
  entry?: EntryBody;
}

/** Creates an event; returns the temporary id, or null when there is no calendar to put it in. */
export async function createEvent({ event, collections, people, me, calendar, entry }: CreateRequest): Promise<string | null> {
  const collection = collectionFor(calendarChoice(calendar), collections, me) ?? collections.find((c) => c.computed === '' && !c.readOnly);
  if (!collection) return null;
  // The next event, made any way, starts on the calendar this one went on.
  useCalendarPrefs.getState().setLastCalendar(collection.family ? 'family' : 'personal');
  const forIds = event.for ?? [];
  const lanes = eventLanes(forIds, people, collection);
  const hue = eventHue(forIds, people, collection);
  return queueCreate({ collection: collection.id, event, lanes, hue, ...(entry ? { entry } : {}) });
}
