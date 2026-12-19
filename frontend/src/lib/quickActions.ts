/**
 * @file quickActions.ts
 * @description The quick actions a person puts on a thread row: up to four in the desktop row's hover tray, and one for each swipe on a phone. The catalogue (Archive, Delete, Read or unread, Star, Snooze, Move, Remind me if no reply, Spam) holds only what a thread's menu already does, and `rowAction` says what an action is on one row right now (Archive is "Back to Inbox" outside the Inbox, Read flips with the row) or that the row has no such action there (no Delete in Trash, no Spam in Sent, Remind only in Sent). Actions that need a choice (Snooze, Move, Remind) open that part of the row's menu.
 * The person's choice is kept on the person (stores/myQuickActions); these are the defaults while they have none, and the pure edits Settings › Mail list makes to it.
 * Used by: stores/myQuickActions, the thread row (RowTray) and Settings › Mail list.
 */
import type { LineName } from '@frameer/icons/LineIcon';
import type { QuickActionChoice, QuickActionId } from '@/api/types';
import type { MailFolder, ThreadRow } from '@/api/mailTypes';
import { canReturnToInbox, type Place } from './mailSelection';

export type QuickAction = QuickActionId;

export interface QuickActionInfo {
  id: QuickAction;
  /** The chip's word in Settings and the swipe's word on the phone. */
  label: string;
  line: LineName;
}

const ARCHIVE: QuickActionInfo = { id: 'archive', label: 'Archive', line: 'archive' };

export const QUICK_ACTIONS: readonly QuickActionInfo[] = [
  ARCHIVE,
  { id: 'read', label: 'Read', line: 'markread' },
  { id: 'snooze', label: 'Snooze', line: 'snooze' },
  { id: 'delete', label: 'Delete', line: 'trash' },
  { id: 'star', label: 'Star', line: 'star' },
  { id: 'move', label: 'Move', line: 'moveto' },
  { id: 'remind', label: 'Remind', line: 'bell' },
  { id: 'spam', label: 'Spam', line: 'spam' },
];

/** How many actions the desktop row's tray holds (the … menu comes after them). The server allows no more (docs/api/household.md). */
export const HOVER_SLOTS = 4;
/** What a person who never chose has: the tray's Archive, Read or unread, Snooze and Delete; Read or unread to the right and Archive to the left on a phone. */
export const DEFAULT_QUICK_ACTIONS: Readonly<QuickActionChoice> = Object.freeze<QuickActionChoice>({ hover: ['archive', 'read', 'snooze', 'delete'], swipeRight: 'read', swipeLeft: 'archive' });

/** A slot of the choice: one of the tray's, or a swipe. */
export type QuickSlot = { kind: 'hover'; index: number } | { kind: 'swipe'; side: 'right' | 'left' };

/** The choice with `action` in `slot` (null empties it). The tray fills from the left, so a pick past its end lands in the first free slot; an action already in another tray slot moves here and the action this slot held takes its place. */
export function placeAction(choice: QuickActionChoice, slot: QuickSlot, action: QuickAction | null): QuickActionChoice {
  if (slot.kind === 'swipe') return slot.side === 'right' ? { ...choice, swipeRight: action } : { ...choice, swipeLeft: action };
  const slots: (QuickAction | null)[] = Array.from({ length: HOVER_SLOTS }, (_, i) => choice.hover[i] ?? null);
  const at = Math.min(Math.max(0, slot.index), choice.hover.length, HOVER_SLOTS - 1);
  const was = action ? slots.indexOf(action) : -1;
  if (was >= 0) slots[was] = slots[at] ?? null;
  slots[at] = action;
  return { ...choice, hover: slots.filter((a): a is QuickAction => a !== null) };
}

/** The action in `slot`, or null when it is empty. */
export function actionIn(choice: QuickActionChoice, slot: QuickSlot): QuickAction | null {
  if (slot.kind === 'swipe') return slot.side === 'right' ? choice.swipeRight : choice.swipeLeft;
  return choice.hover[slot.index] ?? null;
}

export function quickInfo(id: QuickAction): QuickActionInfo {
  return QUICK_ACTIONS.find((a) => a.id === id) ?? ARCHIVE;
}

/** An action as it is on one row: `do` runs at once, `pick` opens that part of the row's menu (its id in threadMenu). */
export interface RowAction {
  id: QuickAction;
  label: string;
  line: LineName;
  kind: 'do' | 'pick';
  /** The id of the threadMenu item whose choices a `pick` opens. */
  menu?: 'snooze' | 'move' | 'remind';
  danger?: boolean;
  /** A toggle's state (the star): its name stays, pressed while it is on. */
  pressed?: boolean;
}

/** What `id` is on `row` in `place`, or null where the row has no such action. */
export function rowAction(id: QuickAction, row: Pick<ThreadRow, 'inbox' | 'folders' | 'unread' | 'flagged' | 'snoozedUntil'>, place: Place | undefined, folders?: readonly MailFolder[]): RowAction | null {
  switch (id) {
    case 'archive':
      if (row.inbox) return { id, label: 'Archive', line: 'archive', kind: 'do' };
      return canReturnToInbox(row, place, folders) ? { id, label: 'Back to Inbox', line: 'inbox', kind: 'do' } : null;
    case 'read':
      return row.unread ? { id, label: 'Mark as read', line: 'markread', kind: 'do' } : { id, label: 'Mark as unread', line: 'markunread', kind: 'do' };
    case 'star':
      return { id, label: 'Star', line: 'star', kind: 'do', pressed: row.flagged };
    case 'delete':
      return place === 'trash' ? null : { id, label: 'Delete', line: 'trash', kind: 'do', danger: true };
    case 'spam':
      return place === 'sent' || place === 'drafts' || place === 'spam' ? null : { id, label: 'Spam', line: 'spam', kind: 'do' };
    case 'snooze':
      return row.inbox || row.snoozedUntil ? { id, label: row.snoozedUntil ? 'Snoozed: change or wake' : 'Snooze', line: 'snooze', kind: 'pick', menu: 'snooze' } : null;
    case 'move':
      return { id, label: 'Move to folder', line: 'moveto', kind: 'pick', menu: 'move' };
    case 'remind':
      return place === 'sent' ? { id, label: 'Remind me if no reply', line: 'bell', kind: 'pick', menu: 'remind' } : null;
  }
}

/** The short word a swipe shows under the finger. */
export function swipeWord(action: RowAction): string {
  if (action.id === 'read') return action.line === 'markread' ? 'Read' : 'Unread';
  if (action.id === 'star') return action.pressed ? 'Unstar' : 'Star';
  if (action.id === 'archive') return action.label === 'Archive' ? 'Archive' : 'Inbox';
  return quickInfo(action.id).label;
}
