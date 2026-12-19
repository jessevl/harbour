/**
 * @file mailFlow.ts
 * @description The pure part of working through mail as a mail client does: which thread opens when the open one leaves the list (the one below, the one above at the end; never one that leaves with it), where J and K start when nothing is open (from the last thread read, not the top), and where Undo of a move to Spam or Trash puts a thread back (where it came from: the Inbox, the folder on screen, the account's Archive, Spam).
 * Used by: the mail page, the thread list, the mail store and mailBulk.
 */
import type { Box, MailFolder, ThreadRow } from '@/api/mailTypes';
import { folderLabel } from './mailSelect';
import { placeOf } from './mailSelection';

/** Where a thread moves: a folder of its account, or the account's Inbox, Spam or Trash. */
export type MoveTarget = { folder: string; name: string } | { to: 'inbox' | 'spam' | 'trash' };

/** The last thread open in a list and its place in it, for J and K once nothing is open. */
export interface ListPosition {
  /** The list it was in (`box:inbox:inbox`, `folder:<id>`). */
  list: string;
  id: string;
  index: number;
}

/** The thread to open once `leaving` have left the list `before` (as it was, with them in it) while `current` was open: the next one below that stays, else the nearest one above. Null when nothing stays, or when `current` was not in the list. */
export function nextAfterLeaving(before: readonly Pick<ThreadRow, 'id'>[], current: string, leaving: readonly string[]): string | null {
  const at = before.findIndex((r) => r.id === current);
  if (at < 0) return null;
  const stays = (i: number): string | null => {
    const id = before[i]?.id;
    return id !== undefined && !leaving.includes(id) ? id : null;
  };
  for (let i = at + 1; i < before.length; i += 1) {
    const id = stays(i);
    if (id) return id;
  }
  for (let i = at - 1; i >= 0; i -= 1) {
    const id = stays(i);
    if (id) return id;
  }
  return null;
}

/** J (1) and K (-1) with nothing open: one step from the last thread read when it is still listed; when it left, the row now in its place (J) or the one above that (K); with no last position, the first row. */
export function stepFrom(rows: readonly Pick<ThreadRow, 'id'>[], last: Pick<ListPosition, 'id' | 'index'> | null, step: 1 | -1): string | null {
  if (rows.length === 0) return null;
  const clamp = (i: number) => Math.min(rows.length - 1, Math.max(0, i));
  if (!last) return rows[0]?.id ?? null;
  const at = rows.findIndex((r) => r.id === last.id);
  if (at >= 0) return rows[clamp(at + step)]?.id ?? null;
  return rows[clamp(step === 1 ? last.index : last.index - 1)]?.id ?? null;
}

/** Where Undo of a move to Spam or Trash puts a thread: back in the Inbox for Inbox mail, in Spam for mail moved out of Spam, in the folder on screen, in its account's Archive from the Archive box, in its account's Sent from the Sent box (mail of the person's own); anything else comes back to the Inbox. */
export function returnTarget(row: Pick<ThreadRow, 'inbox' | 'account'>, view: { kind: 'box'; box: Box } | { kind: 'folder'; folder: string } | null, folders: readonly MailFolder[]): MoveTarget {
  if (row.inbox || !view) return { to: 'inbox' };
  const place = placeOf(view, folders);
  if (place === 'spam') return { to: 'spam' };
  if (view.kind === 'folder') {
    const shown = folders.find((f) => f.id === view.folder);
    if (shown) return { folder: shown.id, name: folderLabel(shown) };
  }
  if (place === 'sent') {
    const sent = folders.find((f) => f.account === row.account && f.role === 'sent');
    if (sent) return { folder: sent.id, name: sent.name };
  }
  if (place === 'archive') {
    const archive = folders.find((f) => f.account === row.account && f.role === 'archive');
    if (archive) return { folder: archive.id, name: archive.name };
  }
  return { to: 'inbox' };
}
