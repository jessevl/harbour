/**
 * @file mailLeave.ts
 * @description Tells the mail page when threads leave the list on screen through the person's own action (Archive, Back to Inbox, a move, Spam, Trash, Snooze, Move to Home mailbox, a mute that takes a thread off its chip; one thread or a selection, from the bar, a key, a row's menu, the phone's sheets or a drop), with the list as it was before, so the page can open the next thread when the open one went. A thread that leaves because of another device (realtime) is not told and stays open.
 * Used by: the mail store, mailBulk and the mail page.
 */
import type { ThreadRow } from '@/api/mailTypes';

export interface Leaving {
  ids: readonly string[];
  /** The list as it was, with the leaving threads still in it. */
  before: readonly ThreadRow[];
}

type Listener = (leaving: Leaving) => void;

const listeners = new Set<Listener>();

/** Follows the threads that leave until the returned function runs. */
export function onThreadsLeave(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function threadsLeave(ids: readonly string[], before: readonly ThreadRow[]): void {
  for (const listener of listeners) listener({ ids, before });
}
