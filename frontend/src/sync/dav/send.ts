/**
 * @file send.ts
 * @description Sends one queued write to the server and says what came back: the object a write changed, the real id of a created event, the event an Undo of a delete brought back, and the `conflicts` the server listed (fields someone else changed too; the last writer won). Events and dinners are sent here; the contacts operations register their own senders (`registerSender`), so this file does not know the contacts API.
 * Used by: the queue processor.
 */
import { checkIn, undoCheckIn } from '@/api/helperApi';
import { createEvent, deleteEvent, deleteMealRecord, patchEvent, sendGuestUpdate, upsertMeal } from '@/api/calendarApi';
import { restoreEvent } from '@/api/deletedApi';
import type { CalObject, FieldChange, Meal, PatchBody } from '@/api/davTypes';
import { statusOf } from '../engine/utils';
import type { CareQueueBody } from '../careQueue';
import type { OpName, QueuedOp } from '../offlineDb';
import type { CreateOp, DeleteOp, QueuedPatch, RestoreOp } from './optimistic';

export interface SendOutcome {
  object?: CalObject;
  conflicts?: string[];
  /** A queued create got its real id. */
  replaced?: { from: string; to: string };
}

export type Sender = (op: QueuedOp) => Promise<SendOutcome>;

const senders = new Map<OpName, Sender>();

/**
 * Adds the sender of an operation this file does not know (the contacts operations do this once).
 * @public Called by the contacts operations (dav/contactsOperations.ts).
 */
export function registerSender(name: OpName, sender: Sender): void {
  senders.set(name, sender);
}

/** The body the operation queued it with. */
function bodyOf<T>(op: QueuedOp): T {
  return op.body as T;
}

/**
 * Undo of a delete. A partial delete gets its series' dates back by a patch (the values only: no `from`, so nothing is
 * reported as a conflict); a "this and following" from the first occurrence deleted the whole event, which the patch
 * finds gone (404), so it is restored instead. A whole event is restored from Recently deleted; 409 says it is back
 * already (another device's Undo), which is what was asked.
 */
async function undoDelete(id: string, undo: RestoreOp): Promise<SendOutcome> {
  if (undo.scope !== 'series' && undo.dates) {
    const changes: Record<string, FieldChange> = {};
    for (const [field, to] of Object.entries(undo.dates)) changes[field] = { from: undefined, to };
    try {
      const result = await patchEvent(id, { scope: 'series', changes });
      return { object: result.object };
    } catch (error) {
      if (statusOf(error) !== 404) throw error;
    }
  }
  try {
    return { object: await restoreEvent(id) };
  } catch (error) {
    if (statusOf(error) === 409) return {};
    throw error;
  }
}

export async function sendOperation(op: QueuedOp): Promise<SendOutcome> {
  switch (op.op) {
    case 'event.create': {
      const create = bodyOf<CreateOp>(op);
      const result = await createEvent(create.request, create.preview);
      return { object: result.object, replaced: { from: op.target, to: result.object.id } };
    }
    case 'event.patch': {
      // The preview is for drawing the block while the write waits; the server is not told about it.
      const { scope, recurrenceId, changes } = bodyOf<QueuedPatch>(op);
      const request: PatchBody = { ...(scope ? { scope } : {}), ...(recurrenceId ? { recurrenceId } : {}), changes };
      const result = await patchEvent(op.target, request, op.ifMatch);
      return { object: result.object, conflicts: result.conflicts };
    }
    case 'event.delete':
      await deleteEvent(op.target, { ...bodyOf<DeleteOp>(op), ...(op.ifMatch ? { ifMatch: op.ifMatch } : {}) });
      return {};
    case 'event.restore':
      return undoDelete(op.target, bodyOf<RestoreOp>(op));
    case 'event.guests.update':
      // Queued behind the patches it is about, so the server mails the event as the person left it.
      await sendGuestUpdate(op.target, bodyOf<{ attendees: string[] }>(op).attendees);
      return {};
    case 'meal.upsert': {
      const { id, date, dish, cook, verb, anyone, noCooking, reason } = bodyOf<Meal>(op);
      await upsertMeal({ date, dish, cook, verb, anyone, noCooking, reason }, id.startsWith('tmp-') ? undefined : id);
      return {};
    }
    case 'care.checkin': {
      const { legs, at } = bodyOf<CareQueueBody>(op);
      await checkIn(legs, at);
      return {};
    }
    case 'care.checkin.undo':
      await undoCheckIn(bodyOf<CareQueueBody>(op).legs);
      return {};
    case 'meal.delete':
      await deleteMealRecord(op.target);
      return {};
    default: {
      const sender = senders.get(op.op);
      if (!sender) throw Object.assign(new Error(`No sender for ${op.op}`), { status: 400 });
      return sender(op);
    }
  }
}
