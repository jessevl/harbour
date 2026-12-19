/**
 * @file RowTray.tsx
 * @description A thread row's quick actions on a desktop, the tray: the actions the person chose (Settings › Mail list, up to four, kept on the person: stores/myQuickActions) as round icon buttons with tooltips, then the … menu; it takes the place of the date and the paperclip at the row's end while the pointer or the keyboard focus is on the row, so nothing it covers is text. An action the row has no use for in this place is left out (no Delete in Trash), and one that needs a choice (Snooze, Move, Remind) opens that part of the row's menu under its button. On a phone the person's actions are the row's two swipes instead (rowQuickActions useRowSwipes).
 * Used by: ThreadRow.
 */
import { useEffect } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { ThreadRow } from '@/api/mailTypes';
import { rowAction, type RowAction } from '@/lib/quickActions';
import type { Place } from '@/lib/mailSelection';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useQuickActions } from '@/stores/myQuickActions';
import { runQuickAction, type OpenPick } from './rowQuickActions';

const TRAY_BUTTON = 'flex h-7 w-7 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--paper-3)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function RowTray({ row, place, subject, openPick, onMenu }: { row: ThreadRow; place?: Place; subject: string; openPick: OpenPick; onMenu: (button: HTMLElement) => void }) {
  const chosen = useQuickActions().hover;
  const folders = useMailAccountsStore((s) => s.folders[row.account]);
  // Move lists the account's folders: they are fetched while the pointer is on the row, before the button is pressed.
  const wantsFolders = chosen.includes('move') || chosen.includes('archive');
  useEffect(() => {
    if (wantsFolders && !useMailAccountsStore.getState().folders[row.account]) void useMailAccountsStore.getState().loadFolders(row.account);
  }, [wantsFolders, row.account]);
  const actions = chosen.map((id) => rowAction(id, row, place, folders)).filter((a): a is RowAction => a !== null);
  return (
    <span role="group" aria-label={`Quick actions for ${subject}`} className="flex flex-shrink-0 items-center gap-0.5 pl-1 pr-2" data-testid="row-flags">
      {actions.map((action) => (
        <button
          key={action.id}
          type="button"
          aria-label={action.label}
          title={action.label}
          aria-haspopup={action.kind === 'pick' ? 'menu' : undefined}
          aria-pressed={action.pressed}
          onClick={(event) => runQuickAction(action, row, openPick, event.currentTarget)}
          className={`${TRAY_BUTTON} ${action.danger ? 'hover:!text-[var(--hue-red-ink)]' : ''}`}
          data-testid={`row-${action.id}`}
        >
          {action.id === 'read' ? (
            // Read or unread is the dot itself: filled while the mail is unread, a ring once read.
            <span aria-hidden="true" className={`h-2.5 w-2.5 rounded-full border-[1.5px] border-current ${row.unread ? 'bg-current' : ''}`} />
          ) : (
            <LineIcon name={action.line} size={17} inherit on={action.pressed === true} />
          )}
        </button>
      ))}
      <button type="button" aria-label={`Actions for ${subject}`} title="More" aria-haspopup="menu" data-testid="row-actions" onClick={(event) => onMenu(event.currentTarget)} className={TRAY_BUTTON}>
        <LineIcon name="more" size={17} inherit />
      </button>
    </span>
  );
}
