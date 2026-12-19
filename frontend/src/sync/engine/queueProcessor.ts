/**
 * @file queueProcessor.ts
 * @description Replays the queue of local writes against the server, oldest first. A network failure or rate limit pauses the queue and tries again later (backoff); a session that ended (401) pauses it with every write kept, for the same person's next sign-in (the session-expired prompt opens from the 401); a rejection retrying cannot fix (a permanent 4xx) drops the write and refetches, so one bad write never blocks the ones behind it; a 5xx keeps the write and waits, so later writes never overtake it. Each write holds its collection's lock while it is sent (and, for the last of a pass, while the windows are refetched), so the realtime message it causes finds the version known and is recognised as its own echo.
 *
 * Used by: the engine.
 */
import { offlineDb, dequeue, markFailed, pendingCount, pendingOps, type QueuedOp } from '../offlineDb';
import { ClientResponseError } from 'pocketbase';
import { getObject, responseStatus } from '@/api/calendarApi';
import { statusFailureMessage } from '@/api/requestError';
import type { CalObject } from '@/api/davTypes';
import { isRecord } from '@/api/parse';
import type { CreateOp } from '../dav/optimistic';
import { sendOperation, type SendOutcome } from '../dav/send';
import type { SyncEventEmitter } from './events';
import { persistHLCState } from './hlcState';
import { noteReplaced } from './replacedIds';
import { withRecordLock } from './recordLocks';
import { describeError, isNetworkError, isPermanentError, isSessionEnded, statusOf } from './utils';

export interface QueueRunner {
  isOnline: () => boolean;
  /** Guards against two runs at once. */
  running: { current: boolean };
  emitter: SyncEventEmitter;
  scheduleSync: (delayMs?: number) => void;
  /** Refetches the open windows (conditional), after writes were sent. */
  refresh: () => Promise<void>;
  /** Sends one write; the engine passes `sendOperation`. */
  send?: (op: QueuedOp) => Promise<SendOutcome>;
}

/** The lock a write holds: its collection (so realtime messages of that collection wait), or `meals`. */
export async function lockKeyOf(op: QueuedOp): Promise<string> {
  if (op.op.startsWith('meal')) return 'meals';
  if (op.op.startsWith('care')) return 'care';
  if (op.op.startsWith('mail')) return 'mail';
  if (op.op === 'event.create') return `calendar/${(op.body as CreateOp).collection}`;
  const object = await offlineDb.objects.get(op.target);
  return `calendar/${object?.collection ?? op.target}`;
}

/** A created event has its real id: queued writes that named the temporary one now name it, and the temporary object goes. */
async function replaceTempId(from: string, to: string, emitter: SyncEventEmitter): Promise<void> {
  const queued = await offlineDb.queue.filter((op) => op.target === from).toArray();
  await offlineDb.transaction('rw', offlineDb.queue, offlineDb.objects, async () => {
    for (const op of queued) if (op.seq !== undefined) await offlineDb.queue.update(op.seq, { target: to });
    await offlineDb.objects.delete(from);
  });
  noteReplaced(from, to);
  emitter.emit({ type: 'id-replaced', from, to });
}

async function settle(op: QueuedOp, outcome: SendOutcome, emitter: SyncEventEmitter): Promise<void> {
  if (outcome.object) await offlineDb.objects.put(outcome.object);
  if (outcome.replaced) await replaceTempId(outcome.replaced.from, outcome.replaced.to, emitter);
  if (outcome.conflicts && outcome.conflicts.length > 0) emitter.emit({ type: 'conflicts', objectId: op.target, fields: outcome.conflicts });
}

/** The object a 412 carries (`data.object`), when it is one. */
function objectIn412(error: unknown): CalObject | null {
  if (!(error instanceof ClientResponseError)) return null;
  const data: unknown = error.response.data;
  return isRecord(data) && isRecord(data.object) && typeof data.object.id === 'string' ? (data.object as unknown as CalObject) : null;
}

/** After a 412 the device takes the object as the server says it is now (the 412 carries it), and the panel can say "Changed elsewhere". */
async function refetchObject(id: string, error: unknown, emitter: SyncEventEmitter): Promise<void> {
  try {
    await offlineDb.objects.put(objectIn412(error) ?? (await getObject(id)));
  } catch {
    // The object is gone or unreachable; the window refetch below shows the truth.
  }
  emitter.emit({ type: 'changed-elsewhere', objectId: id });
}

async function runOne(op: QueuedOp, last: boolean, runner: QueueRunner): Promise<void> {
  const send = runner.send ?? sendOperation;
  const key = await lockKeyOf(op);
  await withRecordLock(key, async () => {
    const outcome = await send(op);
    await settle(op, outcome, runner.emitter);
    if (op.seq !== undefined) await dequeue(op.seq);
    if (last) await runner.refresh();
  });
}

/** What a dropped write says: the server's own words only for a conflict or a refusal, else a sentence for the status; the raw text goes to the console. */
function droppedWords(error: unknown, said: string): string {
  const status = responseStatus(error) ?? statusOf(error) ?? 0;
  console.warn('[sync] write dropped', status, said);
  return statusFailureMessage(status, 'The server did not take the change and it was dropped', error instanceof ClientResponseError ? String(error.response.message ?? '') : said);
}

/** Handles a failed write. Returns true when the queue must stop (the write stays and waits). */
async function handleFailure(op: QueuedOp, error: unknown, runner: QueueRunner): Promise<boolean> {
  const { emitter } = runner;
  const message = describeError(error);
  if (isNetworkError(error)) {
    // The write is fine and the connection is not: pause instead of burning retries.
    if (op.seq !== undefined) await markFailed(op.seq, message);
    emitter.emit({ type: 'sync-error', operation: op.op, message: 'Offline. Changes are kept and sent when you are back.', permanent: false });
    runner.scheduleSync(statusOf(error) === 429 ? 10_000 : 5_000);
    return true;
  }
  if (isSessionEnded(error)) {
    // Nothing is wrong with the write: the person has to sign in again. No attempt is counted and no retry is
    // scheduled; the queue runs again once they have (the page reloads), or at the next write or reconnection.
    emitter.emit({ type: 'sync-error', operation: op.op, message: 'Signed out. Changes are kept and sent when you sign in again.', permanent: false });
    return true;
  }
  if (isPermanentError(error) || statusOf(error) === 404) {
    if (op.seq !== undefined) await dequeue(op.seq);
    if (responseStatus(error) === 412 || statusOf(error) === 412) await refetchObject(op.target, error, emitter);
    emitter.emit({ type: 'sync-error', operation: op.op, message: droppedWords(error, message), permanent: true });
    await runner.refresh().catch(() => undefined);
    return false;
  }
  // A server error: later writes wait for this one, so the order holds.
  if (op.seq !== undefined) await markFailed(op.seq, message);
  emitter.emit({ type: 'sync-error', operation: op.op, message, permanent: false });
  runner.scheduleSync(5_000);
  return true;
}

/** Processes the queue once, in order. */
export async function processQueue(runner: QueueRunner): Promise<void> {
  const { emitter, running } = runner;
  if (running.current || !runner.isOnline()) return;
  running.current = true;
  emitter.emit({ type: 'sync-start' });
  let stopped = false;
  try {
    // Writes made while a pass runs are not in its snapshot; take another until a pass leaves nothing behind.
    let pass = await pendingOps();
    while (pass.length > 0 && !stopped) {
      for (const [index, snapshot] of pass.entries()) {
        // An earlier write of this pass may have changed this one (a created event's real id).
        const op = snapshot.seq === undefined ? snapshot : await offlineDb.queue.get(snapshot.seq);
        if (!op) continue;
        const wait = op.nextAt - Date.now();
        if (wait > 0) {
          runner.scheduleSync(wait);
          stopped = true;
          break;
        }
        try {
          await runOne(op, index === pass.length - 1, runner);
        } catch (error) {
          stopped = await handleFailure(op, error, runner);
          if (stopped) break;
        }
      }
      pass = stopped ? [] : await pendingOps();
    }
    await persistHLCState().catch(() => undefined);
  } finally {
    running.current = false;
    emitter.emit({ type: 'sync-complete', pendingCount: await pendingCount() });
  }
  if (!stopped && (await pendingCount()) > 0) runner.scheduleSync(0);
}
