/**
 * @file mailGoing.ts
 * @description The threads on their way out of a list (Archive, a move, Snooze, Block sender). The row goes from the screen at once, while the provider takes a second or more; a list the server read before it was done (a refresh after reading a mail, a realtime change, the refresh of the archive before this one) still holds the thread, and would put the row back for a moment. This knows which answers are that old: a thread is hidden from its list while its action runs, and after it from every list that was asked for before it ended. An action that fails is dropped here before its row is put back.
 * Used by: mailStore, mailBulk.
 */
import type { BoxAnswer, ThreadRow } from '@/api/mailTypes';
import type { MailView } from './mailStore';

/** A list answer with when it was asked for (Going.stamp). */
export type AskedAnswer = BoxAnswer & { asked: number };

/** How many ended actions are remembered; an answer older than the last hundred is not on its way any more. */
const KEPT = 100;

/** The same box (the Inbox or its Updates), or the same folder: a thread that leaves one leaves them all. */
export const sameList = (a: MailView, b: MailView): boolean => (a.kind === 'box' && b.kind === 'box' ? a.box === b.box : a.kind === 'folder' && b.kind === 'folder' && a.folder === b.folder);

interface Entry {
  mark: number;
  view: MailView;
  /** When the action ended; null while it runs. */
  ended: number | null;
}

export class Going {
  private readonly entries = new Map<string, Entry>();
  /** Counts what happens (a list asked for, an action ended), so before and after are plain numbers. */
  private clock = 0;

  /** The moment a list is asked for. */
  stamp(): number {
    this.clock += 1;
    return this.clock;
  }

  /** A thread leaves the list of `view`; answers the mark that ends or cancels this action. */
  begin(thread: string, view: MailView): number {
    const mark = this.stamp();
    this.entries.delete(thread);
    this.entries.set(thread, { mark, view, ended: null });
    return mark;
  }

  /** The server did it: lists asked for from now on are right by themselves. */
  end(thread: string, mark: number): void {
    const entry = this.entries.get(thread);
    if (entry?.mark !== mark) return;
    entry.ended = this.stamp();
    for (const [id, old] of this.entries) {
      if (this.entries.size <= KEPT) break;
      if (old.ended !== null) this.entries.delete(id);
    }
  }

  /** It did not happen: the thread belongs in its list again. */
  cancel(thread: string, mark: number): void {
    if (this.entries.get(thread)?.mark === mark) this.entries.delete(thread);
  }

  /** The rows of `view` without the threads on their way out of it, for a list asked for at `asked` (a list from the device has no such moment: only what still runs is hidden). */
  rows(rows: readonly ThreadRow[], view: MailView, asked = Infinity): ThreadRow[] {
    return this.entries.size === 0
      ? [...rows]
      : rows.filter((r) => {
          const entry = this.entries.get(r.id);
          return !entry || !sameList(entry.view, view) || (entry.ended !== null && entry.ended < asked);
        });
  }

  clear(): void {
    this.entries.clear();
  }
}

/** The one the store and the bulk changes share. */
export const going = new Going();
