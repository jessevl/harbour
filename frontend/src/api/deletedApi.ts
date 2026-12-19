/**
 * @file deletedApi.ts
 * @description The typed client of Recently deleted (docs/api/calendars.md): the person's restorable events of the last 30 days, Restore of one, Undo of a delete by the event's id, and Delete for good. With the fixtures switch on nothing is kept, so the list is empty and a restore says it needs the server.
 * Used by: the Recently deleted view (calendar) and the queue's sender of `event.restore` (sync/dav/send.ts).
 */
import { pb } from './client';
import type { CalObject, EventTime } from './davTypes';
import { fixtureMode } from './fixtures/mode';
import { isRecord } from './parse';

/** One event of Recently deleted: what recognises it, never its notes or place. */
export interface DeletedEvent {
  id: string;
  /** The id the event had (and has again after a restore at its old place). */
  object: string;
  collection: string;
  summary: string;
  start?: EventTime;
  end?: EventTime;
  allDay: boolean;
  repeats: boolean;
  guests: number;
  /** The person who deleted it; empty when not known. */
  deletedBy: string;
  via: 'app' | 'phone';
  /** RFC 3339. */
  deletedAt: string;
}

function objectOf(data: unknown): CalObject {
  if (!isRecord(data) || !isRecord(data.object)) throw new Error('The server answered without the event');
  return data.object as unknown as CalObject;
}

export async function listDeleted(): Promise<DeletedEvent[]> {
  if (fixtureMode()) return [];
  const data: unknown = await pb.send('/api/calendar/deleted', { method: 'GET' });
  return isRecord(data) && Array.isArray(data.events) ? (data.events as DeletedEvent[]) : [];
}

/** Restores a kept event from the list; 409 when it is in the calendar again already. */
export async function restoreDeleted(id: string): Promise<CalObject> {
  if (fixtureMode()) throw new Error('Restoring needs the server');
  return objectOf(await pb.send(`/api/calendar/deleted/${encodeURIComponent(id)}/restore`, { method: 'POST', body: {} }));
}

/** Undo of a delete: restores the newest kept copy of the event with that id. */
export async function restoreEvent(objectId: string): Promise<CalObject> {
  if (fixtureMode()) throw new Error('Restoring needs the server');
  return objectOf(await pb.send(`/api/calendar/events/${encodeURIComponent(objectId)}/restore`, { method: 'POST', body: {} }));
}

/** Delete for good: the event can no longer be restored. */
export async function forgetDeleted(id: string): Promise<void> {
  if (fixtureMode()) return;
  await pb.send(`/api/calendar/deleted/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
