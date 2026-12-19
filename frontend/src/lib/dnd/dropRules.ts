/**
 * @file dropRules.ts
 * @description What each drop does and when it is refused, as pure functions so the rules and the hint words are tested without a screen: a thread onto a folder, the Updates row (or back to the Inbox from Updates) or Archive, Spam and Trash; a dinner onto another day (a swap, or a move to an empty day); an address into To, Cc or Bcc.
 *
 * The rules refuse mail into another account's folder, into the folder it is in, and into Sent or Drafts.
 * Used by: lib/dnd/useMailDrops, the Meals drop and the recipient fields.
 */
import type { Meal } from '@/api/davTypes';
import type { ChipFilter, MailFolder } from '@/api/mailTypes';
import { chipWhere } from '@/lib/mailSelect';
import type { MoveTarget } from '@/stores/mailStore';
import type { DraggedThread, RecipientSlot } from './payload';

/** What a drop on a folder does: the move to make, or the reason it is refused. */
export type FolderDrop = { move: MoveTarget; hint: string; refused: false } | { hint: string; refused: true };

const refuse = (hint: string): FolderDrop => ({ hint, refused: true });

/** A thread onto a folder row of the sidebar (or Pinned). The Inbox, Spam and Trash folders map to the account's own moves. */
export function folderDrop(thread: DraggedThread, folder: MailFolder): FolderDrop {
  if (folder.account !== thread.account) return refuse('This folder is in another account');
  if (thread.folders.includes(folder.id)) return refuse(`Already in ${folder.name}`);
  switch (folder.role) {
    case 'sent':
    case 'drafts':
      return refuse(`Mail can’t be moved into ${folder.name}`);
    case 'inbox':
      return thread.inbox ? refuse('Already in the Inbox') : { move: { to: 'inbox' }, hint: 'Move to the Inbox', refused: false };
    case 'junk':
      return { move: { to: 'spam' }, hint: 'Move to Spam', refused: false };
    case 'trash':
      return { move: { to: 'trash' }, hint: 'Move to Trash', refused: false };
    default:
      return { move: { folder: folder.id, name: folder.name }, hint: `Move to ${folder.name}`, refused: false };
  }
}

/** A thread onto the Home mailbox's row in the sidebar: the same move as "Move to Home mailbox", refused for a thread that is there already or has nothing to move. */
export function homeDrop(thread: DraggedThread): { hint: string; refused: boolean } {
  if (thread.home) return { hint: 'Already in the Home mailbox', refused: true };
  if (thread.folders.length > 0 && thread.folders.every((role) => ['sent', 'drafts', 'trash', 'junk'].includes(role))) return { hint: 'Nothing here can be moved', refused: true };
  return { hint: 'Move to the Home mailbox', refused: false };
}

export type BoxDrop = 'inbox' | 'archive' | 'spam' | 'trash';

/** A thread onto Inbox, Archive, Spam or Trash under All accounts. Archive is for what is in the Inbox, the Inbox for what is not. */
export function boxDrop(thread: DraggedThread, box: BoxDrop): { hint: string; refused: boolean } {
  if (box === 'inbox') return thread.inbox ? { hint: 'Already in the Inbox', refused: true } : { hint: 'Move to the Inbox', refused: false };
  if (box === 'archive') return thread.inbox ? { hint: 'Archive', refused: false } : { hint: 'Only mail in the Inbox is archived', refused: true };
  return box === 'spam' ? { hint: 'Move to Spam', refused: false } : { hint: 'Move to Trash', refused: false };
}

/** A thread onto the Inbox's Updates row, or onto the Updates view's way back to the Inbox: only Inbox mail goes under Updates or comes back from it, and not where it is already. */
export function chipDrop(thread: DraggedThread, chip: ChipFilter): { hint: string; refused: boolean } {
  if (!thread.inbox) return { hint: 'Only mail in the Inbox goes under Updates', refused: true };
  if ((thread.chip === 'updates' ? 'updates' : 'inbox') === chip) return { hint: `Already ${chipWhere(chip)}`, refused: true };
  return { hint: `Show ${chipWhere(chip)}`, refused: false };
}

/** The meal's own fields, for writing it on another day. */
const fieldsOf = (m: Meal) => ({ dish: m.dish, cook: m.cook, verb: m.verb, anyone: m.anyone, noCooking: m.noCooking, reason: m.reason });

export interface MealWrite {
  /** The id of the dinner to write. */
  id: string;
  input: ReturnType<typeof fieldsOf> & { date: string };
}

/**
 * Dropping a dinner on another day. Onto a day with a dinner the two swap: each id keeps its own day and takes the other's
 * words, so no day ever holds two dinners between the writes. Onto an empty day the dinner moves there.
 */
export function dinnerDrop(from: Meal, onto: Meal | undefined, date: string): MealWrite[] {
  if (date === from.date) return [];
  if (!onto) return [{ id: from.id, input: { ...fieldsOf(from), date } }];
  return [
    { id: from.id, input: { ...fieldsOf(onto), date: from.date } },
    { id: onto.id, input: { ...fieldsOf(from), date: onto.date } },
  ];
}

export function dinnerHint(from: Meal, onto: Meal | undefined, date: string, dayLabel: string): { hint: string; refused: boolean } {
  if (date === from.date) return { hint: 'Already on this day', refused: true };
  return { hint: onto ? `Swap with ${dayLabel}` : `Move to ${dayLabel}`, refused: false };
}

/** An address into To, Cc or Bcc: not into the field it came from, not where it is already. */
export function addressHint(slot: RecipientSlot, from: RecipientSlot | undefined, present: boolean, name: string): { hint: string; refused: boolean } {
  const label = { to: 'To', cc: 'Cc', bcc: 'Bcc' }[slot];
  if (from === slot) return { hint: `Already in ${label}`, refused: true };
  if (present) return { hint: `${name} is already in ${label}`, refused: true };
  return { hint: from ? `Move to ${label}` : `Add to ${label}`, refused: false };
}
