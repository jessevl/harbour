/**
 * @file rowQuickActions.ts
 * @description What a thread row's quick action does (`runQuickAction`: Archive or Back to Inbox, Read or unread, the star, Delete and Spam at once through the mail store; Snooze, Move and Remind open that part of the row's menu at the button or the row), and the phone's two swipes from the person's choice (`useRowSwipes`).
 * Used by: RowTray (the desktop tray) and ThreadRow (the swipes).
 */
import type { FloatingAnchor } from '@frameer/components';
import type { ThreadRow } from '@/api/mailTypes';
import { rowAction, swipeWord, type QuickAction, type RowAction } from '@/lib/quickActions';
import type { Place } from '@/lib/mailSelection';
import { useMailStore } from '@/stores/mailStore';
import { useQuickActions } from '@/stores/myQuickActions';
import type { SwipeAction } from '@/ui/SwipeRow';
import type { ThreadMenuPart } from './useThreadMenu';

export type OpenPick = (part: ThreadMenuPart, anchor: FloatingAnchor) => void;

/** Runs a quick action on the row; a `pick` opens its part of the menu at `anchor`. */
export function runQuickAction(action: RowAction, row: ThreadRow, openPick: OpenPick, anchor: FloatingAnchor): void {
  const mail = useMailStore.getState();
  switch (action.id) {
    case 'archive':
      void (row.inbox ? mail.archive(row.id) : mail.move(row.id, { to: 'inbox' }));
      return;
    case 'read':
      void mail.setFlags(row.id, { seen: row.unread });
      return;
    case 'star':
      void mail.setFlags(row.id, { flagged: !row.flagged });
      return;
    case 'delete':
      void mail.move(row.id, { to: 'trash' });
      return;
    case 'spam':
      void mail.move(row.id, { to: 'spam' });
      return;
    default:
      if (action.menu) openPick(action.menu, anchor);
  }
}

/** The phone's two swipes from the person's choice: right is `start`, left is `end`. An action the row has no use for leaves that side still. */
export function useRowSwipes(row: ThreadRow, place: Place | undefined, openPick: OpenPick, anchor: () => HTMLElement | null): { start?: SwipeAction; end?: SwipeAction } {
  const { swipeRight: right, swipeLeft: left } = useQuickActions();
  const swipe = (id: QuickAction | null): SwipeAction | undefined => {
    const action = id ? rowAction(id, row, place) : null;
    if (!action) return undefined;
    return {
      label: swipeWord(action),
      icon: action.line,
      onAct: () => {
        const at = anchor();
        if (at) runQuickAction(action, row, openPick, at);
      },
    };
  };
  return { start: swipe(right), end: swipe(left) };
}
