/**
 * @file mailBulk.ts
 * @description One change to the selected threads, optimistic: the rows that an action takes out of the list leave at once, the server makes the change at the provider (one request, grouped per account and folder), and what it could not do comes back to its place and stays selected, with one toast that says how many. Archive's toast has one Undo that puts the threads back in the Inbox; Spam's and Trash's put each thread back where it came from (lib/mailFlow `returnTarget`), and Move to Home mailbox's takes each move back. Threads that leave are told to the page (mailLeave), which opens the next thread when the open one went. The list is read again afterwards, because the server's answer is the truth. With no connection Archive, put back, move, the star and read or unread are queued per thread (sync/mail/mailQueue.ts) and count as done; Move to the Home mailbox, Snooze and chips say "Needs a connection" and change nothing.
 * Used by: MailSelectionPill and the mail drops (dragging a selection).
 */
import { toastError, toastSuccess } from '@frameer/components';
import { bulkThreads, undoThreadHome } from '@/api/mailApi';
import type { BulkAnswer, BulkChange, HomeMove, ThreadRow } from '@/api/mailTypes';
import { returnTarget } from '@/lib/mailFlow';
import { isKeptFailure } from '@/sync/engine/utils';
import { mailOpsMayWait, pendingMailOps, queueThreadAction, type MailQueueAction } from '@/sync/mail/mailQueue';
import { useMailAccountsStore } from './mailAccountsStore';
import { markLeaving } from '@/lib/leaving';
import { going } from './mailGoing';
import { threadsLeave } from './mailLeave';
import { mailOffline, needsConnection } from './mailOffline';
import { useMailSelectionStore } from './mailSelectionStore';
import { useMailStore, type MoveTarget } from './mailStore';

/** The changes that take a thread out of the list it is in. */
const LEAVES = new Set(['archive', 'unarchive', 'move', 'trash', 'spam', 'snooze', 'home']);

/** The change as a queued write, or null when it needs a connection. */
function queueable(change: BulkChange): MailQueueAction | null {
  switch (change.action) {
    case 'archive':
    case 'unarchive':
      return { kind: change.action };
    case 'trash':
    case 'spam':
      return { kind: 'move', to: change.action };
    case 'move':
      return 'folder' in change ? { kind: 'move', folder: change.folder } : { kind: 'move', to: 'inbox' };
    case 'flags':
      return { kind: 'flags', ...(change.seen !== undefined ? { seen: change.seen } : {}), ...(change.flagged !== undefined ? { flagged: change.flagged } : {}) };
    default:
      return null;
  }
}

/** One request for all the threads; with no connection (or writes of these threads still waiting) a queued write each. */
async function bulkOrQueue(ids: readonly string[], change: BulkChange): Promise<BulkAnswer> {
  const action = queueable(change);
  const waiting = action && mailOpsMayWait() ? (await pendingMailOps()).some((op) => ids.includes(op.target)) : false;
  try {
    if (action && (mailOffline() || waiting)) throw Object.assign(new Error('offline'), { status: 0 });
    return await bulkThreads(ids, change);
  } catch (error) {
    if (!action || !isKeptFailure(error)) throw error;
    for (const id of ids) await queueThreadAction(id, action);
    return { done: [...ids], home: [], failed: [] };
  }
}

const threadsWord = (n: number): string => `${n} ${n === 1 ? 'conversation' : 'conversations'}`;

export interface BulkOptions {
  /** What the toast says on success, after "Moved 3 conversations" ("to Receipts"); no toast when absent. */
  success?: (count: number) => string;
  /** What failed, for the error toast ("archived"). */
  verb: string;
}

/** Applies a change to threads; resolves to the ids it reached. */
export async function applyBulk(ids: readonly string[], change: BulkChange, options: BulkOptions): Promise<string[]> {
  if (ids.length === 0) return [];
  if (!queueable(change) && needsConnection()) return [];
  const store = useMailStore;
  const before = store.getState().rows;
  const leaving = LEAVES.has(change.action) && !(change.action === 'snooze' && change.until === null);
  const view = store.getState().view;
  // A list read while the threads are on their way still holds them (mailGoing).
  const marks = new Map(leaving && view ? ids.map((id) => [id, going.begin(id, view)]) : []);
  if (leaving) {
    markLeaving(ids);
    threadsLeave(ids, before);
    store.setState((s) => ({ rows: s.rows.filter((r) => !ids.includes(r.id)) }), false);
  }
  let done: string[] = [];
  let failed: string[] = [...ids];
  let homed: HomeMove[] = [];
  try {
    const answer = await bulkOrQueue(ids, change);
    done = answer.done;
    failed = answer.failed.map((f) => f.id);
    homed = answer.home;
  } catch {
    // Nothing is known to have happened: every thread is put back below.
  }
  for (const [id, mark] of marks) {
    if (failed.includes(id)) going.cancel(id, mark);
    else going.end(id, mark);
  }
  if (leaving && failed.length > 0) {
    // The failed rows return to their places among the ones still listed; rows that arrived meanwhile stay after them.
    store.setState((s) => ({ rows: [...before.filter((r) => failed.includes(r.id) || s.rows.some((x) => x.id === r.id)), ...s.rows.filter((x) => !before.some((r) => r.id === x.id))] }), false);
  }
  // A change that moves threads ends the selection (what failed stays selected); the star and read keep it, to go on with.
  if (leaving || failed.length > 0) useMailSelectionStore.getState().only(failed);
  if (failed.length > 0) {
    toastError(done.length === 0 ? `That could not be ${options.verb}.` : `${failed.length} of ${ids.length} could not be ${options.verb}. They are still selected.`);
  } else if (options.success) {
    const say = options.success(done.length);
    if (change.action === 'archive') toastSuccess(say, () => void undoArchive(done));
    else if (change.action === 'home' && homed.length > 0) toastSuccess(say, () => void undoHomeMoves(homed));
    else if (change.action === 'spam' || change.action === 'trash') {
      const back = returnChanges(done, before);
      toastSuccess(say, () => void undoMoves(back));
    }
    else toastSuccess(say);
  }
  await store.getState().refresh();
  return done;
}

/** Archive's one Undo: the threads go back to the Inbox. */
async function undoArchive(ids: readonly string[]): Promise<void> {
  try {
    await bulkOrQueue(ids, { action: 'unarchive' });
  } catch {
    toastError('That could not be put back.');
    return;
  }
  await useMailStore.getState().refresh();
}

/** Where Undo of Spam or Trash puts each thread back (returnTarget), as one bulk change per place. */
function returnChanges(ids: readonly string[], rows: readonly ThreadRow[]): { change: BulkChange; ids: string[] }[] {
  const view = useMailStore.getState().view;
  const folders = Object.values(useMailAccountsStore.getState().folders).flat();
  const groups = new Map<string, { change: BulkChange; ids: string[] }>();
  for (const id of ids) {
    const row = rows.find((r) => r.id === id);
    const { change } = bulkMove(returnTarget(row ?? { inbox: true, account: '' }, view, folders));
    const key = JSON.stringify(change);
    const group = groups.get(key) ?? { change, ids: [] };
    group.ids.push(id);
    groups.set(key, group);
  }
  return [...groups.values()];
}

/** Undo of Spam or Trash: the threads go back where they came from. */
async function undoMoves(groups: readonly { change: BulkChange; ids: string[] }[]): Promise<void> {
  const results = await Promise.allSettled(groups.map((g) => bulkOrQueue(g.ids, g.change)));
  if (results.some((x) => x.status === 'rejected' || x.value.failed.length > 0)) toastError('Some of that could not be undone.');
  await useMailStore.getState().refresh();
}

/** Undo of a move to the Home mailbox: each thread's move is taken back. */
async function undoHomeMoves(moves: readonly HomeMove[]): Promise<void> {
  const results = await Promise.allSettled(moves.map((m) => undoThreadHome(m.thread, m.undo)));
  if (results.some((x) => x.status === 'rejected')) toastError('Some of that could not be undone.');
  await useMailStore.getState().refresh();
}

/** The words each action's success toast uses; `where` names a folder or Trash for moves. */
export const BULK_WORDS = {
  archive: (n: number) => `Archived ${threadsWord(n)}`,
  move: (where: string) => (n: number) => `Moved ${threadsWord(n)} to ${where}`,
  home: (n: number) => `Moved ${threadsWord(n)} to the Home mailbox`,
  snooze: (when: string) => (n: number) => `Snoozed ${threadsWord(n)} until ${when}`,
  wake: (n: number) => `Woke ${threadsWord(n)}`,
};

/** The ids a drag carries: the whole selection when the dragged thread is one of several selected, else none (the drop acts on the one thread). */
export function draggedSelection(dragged: string): string[] | null {
  const { ids } = useMailSelectionStore.getState();
  return ids.length > 1 && ids.includes(dragged) ? [...ids] : null;
}

/** A single thread's move as the bulk change that does the same, and where it goes in words. */
export function bulkMove(target: MoveTarget): { change: BulkChange; where: string } {
  if ('folder' in target) return { change: { action: 'move', folder: target.folder }, where: target.name };
  if (target.to === 'inbox') return { change: { action: 'move', to: 'inbox' }, where: 'the Inbox' };
  return { change: { action: target.to }, where: target.to === 'spam' ? 'Spam' : 'Trash' };
}
