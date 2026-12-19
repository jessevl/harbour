/**
 * @file mailSelection.ts
 * @description The pure part of selecting several threads: the selection as a list of ids with an anchor, toggling one, a Shift range from the anchor, all on the page, dropping what left the list, and which choices the docked bar offers for what is selected and where (Archive only for Inbox mail, no Trash in Trash, nothing that moves in Sent or Drafts).
 * Used by: mailSelectionStore, ThreadList, ThreadRow and SelectionBar.
 */
import type { Box, MailFolder, ThreadRow } from '@/api/mailTypes';

/** The most threads one request names; the server refuses more. */
export const SELECT_MAX = 100;

export interface Selection {
  /** The selected thread ids in the order they were picked. */
  ids: readonly string[];
  /** The row a Shift range starts from: the one picked last. */
  anchor: string | null;
}

export const NO_SELECTION: Selection = { ids: [], anchor: null };

export const isSelected = (selection: Selection, id: string): boolean => selection.ids.includes(id);

/** Adds the thread, or takes it out when it is in; it becomes the anchor either way. */
export function toggle(selection: Selection, id: string): Selection {
  if (isSelected(selection, id)) return { ids: selection.ids.filter((x) => x !== id), anchor: id };
  if (selection.ids.length >= SELECT_MAX) return selection;
  return { ids: [...selection.ids, id], anchor: id };
}

/** Adds every row between the anchor and `to` (both included), in list order. With no anchor, or when the anchor has left the list, it selects `to` alone. */
export function range(selection: Selection, order: readonly string[], to: string): Selection {
  const end = order.indexOf(to);
  if (end < 0) return selection;
  const start = selection.anchor === null ? -1 : order.indexOf(selection.anchor);
  const [from, until] = start < 0 ? [end, end] : [Math.min(start, end), Math.max(start, end)];
  const ids = [...selection.ids];
  for (const id of order.slice(from, until + 1)) {
    if (!ids.includes(id) && ids.length < SELECT_MAX) ids.push(id);
  }
  return { ids, anchor: to };
}

/** Every row on the page, up to the most one request takes. */
export function all(order: readonly string[]): Selection {
  return { ids: order.slice(0, SELECT_MAX), anchor: order[0] ?? null };
}

/** The selection without the threads that are no longer in the list (archived, moved, woken). The same object when nothing changed. */
export function prune(selection: Selection, order: readonly string[]): Selection {
  if (selection.ids.every((id) => order.includes(id))) return selection;
  const ids = selection.ids.filter((id) => order.includes(id));
  return { ids, anchor: selection.anchor !== null && ids.includes(selection.anchor) ? selection.anchor : (ids[ids.length - 1] ?? null) };
}

/** Where the list is, as far as the bar's choices go. */
export type Place = 'inbox' | 'snoozed' | 'sent' | 'drafts' | 'archive' | 'trash' | 'spam' | 'folder';

export interface BarChoices {
  /** Archive: some selected thread is in the Inbox. */
  archive: boolean;
  /** Back to the Inbox: nothing selected is in it and the place is one mail can come back from. */
  inbox: boolean;
  /** Move to a chip or a folder. */
  move: boolean;
  star: boolean;
  read: boolean;
  /** Snooze: Inbox mail, or what waits already. */
  snooze: boolean;
  trash: boolean;
}

/** What the bar offers for the selected rows in a place. Items that cannot work are left out, not disabled. */
export function barChoices(rows: readonly ThreadRow[], place: Place): BarChoices {
  const outbox = place === 'sent' || place === 'drafts';
  const anyInbox = rows.some((r) => r.inbox);
  return {
    archive: anyInbox,
    inbox: !outbox && !anyInbox && place !== 'snoozed',
    move: !outbox,
    star: true,
    read: true,
    snooze: !outbox && (anyInbox || rows.some((r) => r.snoozedUntil !== '')),
    trash: place !== 'trash',
  };
}

/** "Back to Inbox" makes sense for a thread that has a message somewhere other than the Inbox, Sent and Drafts (Archive, Trash, Spam, a folder). A thread of the person's own mail only (Sent, Drafts) never was in the Inbox. With the folders unknown, the place decides (not Sent or Drafts). */
export function canReturnToInbox(row: Pick<ThreadRow, 'inbox' | 'folders'>, place: Place | undefined, folders: readonly MailFolder[] | undefined): boolean {
  if (row.inbox) return false;
  const held = row.folders ?? [];
  const roles = held.map((id) => folders?.find((f) => f.id === id)?.role);
  if (held.length > 0 && roles.every((role) => role !== undefined)) return roles.some((role) => role !== 'sent' && role !== 'drafts' && role !== 'inbox');
  return place !== 'sent' && place !== 'drafts';
}

/** The place of a view: a box is itself, a folder by its role (a folder whose account is not loaded yet counts as an ordinary one). */
export function placeOf(view: { kind: 'box'; box: Box } | { kind: 'folder'; folder: string }, folders: readonly MailFolder[]): Place {
  if (view.kind === 'box') return view.box;
  const role = folders.find((f) => f.id === view.folder)?.role;
  switch (role) {
    case 'inbox':
    case 'snoozed':
    case 'sent':
    case 'drafts':
    case 'archive':
    case 'trash':
      return role;
    case 'junk':
      return 'spam';
    default:
      return 'folder';
  }
}
