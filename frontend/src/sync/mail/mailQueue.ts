/**
 * @file mailQueue.ts
 * @description The mail writes that may wait on the phone: archive, put back, star, read or unread, and move to a folder, Spam, Trash or the Inbox. Each goes into the ordered write queue as `mail.thread.action` and is replayed with the same calls the online path makes (`threadAction`, `setThreadFlags`). `applyMailQueue` draws the waiting writes into a list and a thread as pure functions, so a reload while offline still shows the thread archived. Move to the Home mailbox, Snooze, chips, mute and everything that writes findings are not queued: they need a connection. Compose and Send need one too.
 * Used by: the mail store, the selection pill (mailBulk) and the queue sender (send.ts reaches it through `registerSender`).
 */
import { setThreadFlags, threadAction } from '@/api/mailApi';
import type { ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { getHLC, serializeHLC } from '../engine/hlc';
import { persistHLCState } from '../engine/hlcState';
import { scheduleSync } from '../engine/scheduler';
import { isKeptFailure } from '../engine/utils';
import { registerSender } from '../dav/send';
import { enqueue, offlineDb, pendingOps, type QueuedOp } from '../offlineDb';

/** The writes a thread takes while offline. */
export type MailQueueAction =
  | { kind: 'archive' }
  | { kind: 'unarchive' }
  | { kind: 'move'; folder: string }
  | { kind: 'move'; to: 'inbox' | 'spam' | 'trash' }
  | { kind: 'flags'; flagged?: boolean; seen?: boolean };

/** The view a list shows, as far as the queue needs it: which box or folder the rows belong to. */
export type QueueView = { kind: 'box'; box: string } | { kind: 'folder'; folder: string };

/**
 * False once the queue is known to hold no mail write: an online write then goes out at once, with no read of the queue first.
 * A write sets it true, a read at load and a moment after each sent write settles it; a write queued by an earlier visit that is acted on within the first milliseconds can overtake, which the server tolerates (each write is independent).
 */
let maybeWaiting = false;

/** True while the queue may hold a mail write; false means none (an online write need not read the queue first). */
export const mailOpsMayWait = (): boolean => maybeWaiting;

function refreshWaiting(): void {
  void pendingMailOps().then((ops) => {
    maybeWaiting = ops.length > 0;
  }, () => undefined);
}
refreshWaiting();

async function record(thread: string, action: MailQueueAction): Promise<void> {
  maybeWaiting = true;
  await enqueue({ hlc: serializeHLC(getHLC().tick()), op: 'mail.thread.action', target: thread, body: action });
  void persistHLCState().catch(() => undefined);
  scheduleSync();
}

/** Queues one write for a thread. */
export function queueThreadAction(thread: string, action: MailQueueAction): Promise<void> {
  return record(thread, action);
}

/** The mail writes still waiting, oldest first. */
export async function pendingMailOps(): Promise<QueuedOp[]> {
  return (await pendingOps()).filter((op) => op.op === 'mail.thread.action');
}

/** Forgets the mail writes still waiting (sign-out: they belong to the person who left). */
export async function clearMailOps(): Promise<void> {
  await offlineDb.queue.filter((op) => op.op === 'mail.thread.action').delete();
  refreshWaiting();
}

async function send(thread: string, action: MailQueueAction): Promise<ThreadRow | null> {
  switch (action.kind) {
    case 'archive':
    case 'unarchive':
      await threadAction(thread, action.kind);
      return null;
    case 'move':
      await threadAction(thread, 'move', 'folder' in action ? { folder: action.folder } : { to: action.to });
      return null;
    case 'flags':
      return setThreadFlags(thread, { ...(action.flagged !== undefined ? { flagged: action.flagged } : {}), ...(action.seen !== undefined ? { seen: action.seen } : {}) });
  }
}

/**
 * Makes the write now; when the network cannot be reached, or the session has ended, it is queued instead and this resolves with `queued`.
 * Any other failure is thrown as is, so the caller puts things back.
 */
export async function sendOrQueue(thread: string, action: MailQueueAction): Promise<{ queued: true } | { queued: false; row: ThreadRow | null }> {
  // A thread with a write still waiting takes the next one behind it, so they reach the provider in the order they were made.
  if ((typeof navigator !== 'undefined' && navigator.onLine === false) || (maybeWaiting && (await pendingMailOps()).some((op) => op.target === thread))) {
    await record(thread, action);
    return { queued: true };
  }
  try {
    return { queued: false, row: await send(thread, action) };
  } catch (error) {
    if (!isKeptFailure(error)) throw error;
    await record(thread, action);
    return { queued: true };
  }
}

type Listener = () => void;
const listeners = new Set<Listener>();

/** Calls `listener` after a queued mail write reached the server (the lists are read again). Returns the stop function. */
export function onMailOpSent(listener: Listener): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

registerSender('mail.thread.action', async (op) => {
  await send(op.target, op.body as MailQueueAction);
  for (const listener of listeners) listener();
  setTimeout(refreshWaiting, 50);
  return {};
});

/** True for the writes that take a thread out of the list `view` shows. */
function leaves(action: MailQueueAction, view: QueueView): boolean {
  switch (action.kind) {
    case 'archive':
      return !(view.kind === 'box' && view.box === 'archive');
    case 'move':
      if ('folder' in action) return !(view.kind === 'folder' && view.folder === action.folder);
      return !(view.kind === 'box' && view.box === action.to);
    default:
      return false;
  }
}

/** The thread's row after the waiting writes: its star and unread mark, or null when the list no longer holds it. */
function rowAfter(row: ThreadRow, ops: readonly QueuedOp[], view: QueueView | null): ThreadRow | null {
  let next = row;
  for (const op of ops) {
    if (op.target !== row.id) continue;
    const action = op.body as MailQueueAction;
    if (view && leaves(action, view)) return null;
    if (action.kind === 'flags') next = { ...next, ...(action.flagged !== undefined ? { flagged: action.flagged } : {}), ...(action.seen !== undefined ? { unread: !action.seen } : {}) };
  }
  return next;
}

/** A list as it will be once the waiting writes are sent. */
export function applyMailQueue(rows: ThreadRow[], ops: readonly QueuedOp[], view: QueueView | null): ThreadRow[] {
  if (ops.length === 0) return rows;
  return rows.flatMap((row) => {
    const next = rowAfter(row, ops, view);
    return next ? [next] : [];
  });
}

/** A thread as it will be once the waiting writes are sent (its marks; the messages' own marks follow the unread mark). */
export function applyMailQueueDetail(detail: ThreadDetail, ops: readonly QueuedOp[]): ThreadDetail {
  const row = rowAfter(detail.thread, ops, null);
  return row && row !== detail.thread ? { ...detail, thread: row } : detail;
}
