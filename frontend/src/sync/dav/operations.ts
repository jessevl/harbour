/**
 * @file operations.ts
 * @description The writes of the calendar, as the views call them: create, patch, delete and its Undo (restore), and dinners. Each stamps the hybrid logical clock, puts the write at the end of the ordered queue and asks for a sync; the change shows at once because every read of a window applies the queue (optimistic.ts), and the request itself is made by the queue processor (send.ts). A patch takes its `from` values from the object as the device holds it when the change is queued, which counts the writes still waiting.
 *
 * Used by: the calendar store and the calendar views.
 */
import type { MealInput } from '@/api/calendarApi';
import type { CalObject, CreateBody, EntryBody, EventFields, FieldChange, Instance, Meal, PatchBody } from '@/api/davTypes';
import { syncEvents } from '../engine/events';
import { getHLC, serializeHLC } from '../engine/hlc';
import { persistHLCState } from '../engine/hlcState';
import { liveId } from '../engine/replacedIds';
import { scheduleSync } from '../engine/scheduler';
import { enqueue, offlineDb, pendingOps, type OpName } from '../offlineDb';
import { guestNames, guestsToTell, touchesGuests, useGuestChangeStore } from '@/stores/guestChangeStore';
import type { CreateOp, DeleteOp, PatchPreview, QueuedPatch, RestoreOp } from './optimistic';

function tempId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 10)}`;
}

/** Queues one write: clock, queue, then the views and the sync hear about it. */
async function record(op: OpName, target: string, body: unknown, ifMatch?: string): Promise<void> {
  const hlc = serializeHLC(getHLC().tick());
  await enqueue({ hlc, op, target, body, ...(ifMatch ? { ifMatch } : {}) });
  void persistHLCState().catch(() => undefined);
  syncEvents.emit({ type: 'windows-changed' });
  scheduleSync();
}

/** The object as this device holds it: what the server last said, with the patches still waiting applied. */
export async function heldObject(id: string): Promise<CalObject | undefined> {
  const stored = await offlineDb.objects.get(id);
  if (!stored) return undefined;
  const master: Record<string, unknown> = { ...stored.master };
  for (const op of await pendingOps()) {
    if (op.op !== 'event.patch' || op.target !== id) continue;
    for (const [field, change] of Object.entries((op.body as PatchBody).changes)) master[field] = change.to;
  }
  return { ...stored, master: master as EventFields };
}

/** An event that does not repeat has no occurrence to name (no recurrenceId); the server takes its whole object as the series. */
function effectiveScope<T extends string>(scope: T | undefined, recurrenceId: string | undefined | null): T | 'series' | undefined {
  return scope === 'occurrence' && !recurrenceId ? 'series' : scope;
}

export interface PatchInput {
  scope?: PatchBody['scope'];
  recurrenceId?: string;
  /** The new value of each changed field. */
  to: Record<string, unknown>;
  /**
   * The value of each changed field as the person saw it when they changed it. It is the `from` the server compares
   * with when no copy of the object is held yet (the panel opened from the window's instance, and the object had not
   * arrived before the device went offline); without it `from` would be null and a change made elsewhere would go
   * unreported.
   */
  shown?: Record<string, unknown>;
  /**
   * The value of each changed field as it was when the person began editing (a draft's starting values). It wins over
   * what the device holds now, so a change that arrived from elsewhere while they edited is reported as a conflict
   * instead of being overwritten without a word.
   */
  started?: Record<string, unknown>;
  /** The colour and lanes the blocks take meanwhile, when who the event is for changes. */
  preview?: PatchPreview;
}

/** Changes some fields of an event or of one occurrence. A following or whole-series change carries the ETag (`If-Match`). */
export async function queuePatch(shownId: string, input: PatchInput): Promise<void> {
  const objectId = liveId(shownId);
  const held = await heldObject(objectId);
  const master: Record<string, unknown> = { ...held?.master };
  const changes: Record<string, FieldChange> = {};
  for (const [field, to] of Object.entries(input.to)) changes[field] = { from: input.started && field in input.started ? input.started[field] : (master[field] ?? input.shown?.[field] ?? null), to };
  const scope = effectiveScope(input.scope, input.recurrenceId);
  const body: QueuedPatch = { ...(scope ? { scope } : {}), ...(input.recurrenceId ? { recurrenceId: input.recurrenceId } : {}), changes, ...(input.preview ? { preview: input.preview } : {}) };
  await record('event.patch', objectId, body, scope === 'following' ? held?.etag : undefined);
  // Guests are never mailed by a save: a change they plan around is asked about once (guestChangeStore).
  const guests = scope === undefined || scope === 'series' ? guestsToTell(held?.master.attendees, held?.master.organizer) : [];
  if (guests.length > 0 && touchesGuests(input.to)) {
    useGuestChangeStore.getState().note({ id: objectId, title: String(input.to.summary ?? held?.master.summary ?? ''), emails: guests.map((g) => g.email), names: guestNames(guests) });
  }
}

/** Queues the "Updated invitation" mail to the guests, behind the writes it is about. */
export async function queueGuestUpdate(shownId: string, emails: string[]): Promise<void> {
  await record('event.guests.update', liveId(shownId), { attendees: emails });
}

export interface CreateInput {
  collection: string;
  /** The full panel's or popover's event, or the fields of a typed line's parse (shown at once; the server parses the text again). */
  event: EventFields;
  /** Set for a typed line: the text, the moment it was parsed, and the edits. */
  entry?: EntryBody;
  lanes: string[];
  hue: Instance['hue'];
}

/** Queues a new event and returns its temporary id; the server's id replaces it when the create is sent. */
export async function queueCreate(input: CreateInput): Promise<string> {
  const id = tempId('tmp');
  const request: CreateBody = input.entry ? { entry: input.entry, collection: input.collection } : { collection: input.collection, event: input.event };
  const body: CreateOp = { request, collection: input.collection, preview: input.event, lanes: input.lanes, hue: input.hue };
  await record('event.create', id, body);
  return id;
}

/**
 * Queues a delete and answers what its Undo queues (queueRestore): a whole event is restored by the server; a delete of
 * one occurrence or of the ones after it carries the series' dates as the device held them. Without a held copy of a
 * repeating event's dates there is nothing to put back, and the answer is undefined (no Undo).
 */
export async function queueDelete(shownId: string, op: DeleteOp = {}): Promise<RestoreOp | undefined> {
  // A block drawn before its create was sent still names the temporary id; the saved event has another.
  const objectId = liveId(shownId);
  const scope = effectiveScope(op.scope, op.recurrenceId);
  const whole = scope === undefined || scope === 'series' || scope === 'following';
  const held = whole ? await offlineDb.objects.get(objectId) : undefined;
  const undo = scope === undefined || scope === 'series' ? { scope: 'series' as const } : await partialUndo(objectId, scope);
  await record('event.delete', objectId, { ...op, ...(scope ? { scope } : {}) }, held?.etag);
  return undo;
}

/** The dates a delete of one occurrence (an EXDATE, or an RDATE less) or of a tail (a shorter rule) changes. */
async function partialUndo(objectId: string, scope: 'occurrence' | 'following'): Promise<RestoreOp | undefined> {
  const held = await heldObject(objectId);
  if (!held) return undefined;
  const { exdates, rdates, rrule } = held.master;
  const dates: Record<string, unknown> = { exdates: exdates ?? [] };
  if (rdates && rdates.length > 0) dates.rdates = rdates;
  if (scope === 'following' && rrule) dates.rrule = rrule;
  return { scope, dates };
}

/** Undo of a queued delete: the restore goes behind it in the queue, and until both are sent neither shows. */
export async function queueRestore(shownId: string, undo: RestoreOp): Promise<void> {
  await record('event.restore', liveId(shownId), undo);
}

/** Plans or changes the dinner of a day. A day with a dinner already is changed; a new one gets a temporary id. */
export async function queueMeal(input: MealInput, existing?: Meal): Promise<void> {
  const meal: Meal = { id: existing?.id ?? tempId('tmp-meal'), ...input };
  await record('meal.upsert', meal.id, meal);
}

export async function queueMealDelete(id: string): Promise<void> {
  await record('meal.delete', id, null);
}
