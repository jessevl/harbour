/**
 * @file MailSelectionPill.tsx
 * @description What several selected threads offer: Frameer's floating selection pill at the bottom centre of the mail stage (above the tab bar on a phone) with the count and Clear, then icons with a name and a tooltip: Archive (or Back to Inbox), Snooze (B; Wake now when every selected thread waits), Move (the Inbox or Updates, a folder of their account, Spam), Move to Home mailbox (when one of them may go), the star, Unread, and Trash after a rule. The star and Unread are toggles that show the selection's state (aria-pressed when every selected thread has it). Choices that cannot work are left out (lib/mailSelection `barChoices`): no Archive for mail outside the Inbox, no moves (Spam among them) in Sent and Drafts, no Spam in Spam, no Trash in Trash. Each change is optimistic (mailBulk) with one Undo for Archive, Spam, Trash and Move to Home mailbox; when the open thread is among the threads that leave, the page opens the next one. Snooze and Move open their menus upward, Move no taller than the room above the pill. A new bulk action is one more entry in `actions`.
 * Used by: the mail page.
 */
import { useEffect } from 'react';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { SelectionPill, type SelectionPillAction } from '@frameer/components';
import { CHIPS, type ThreadRow } from '@/api/mailTypes';
import { nowIn } from '@/lib/calendarDates';
import { laterWords } from '@/lib/compose';
import { canMoveHome, chipLabel, moveTargets } from '@/lib/mailSelect';
import { barChoices, type Place } from '@/lib/mailSelection';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { applyBulk, BULK_WORDS } from '@/stores/mailBulk';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { ITEM } from './barStyles';
import { Dropdown } from './MailBar';
import { SnoozeMenu } from './SnoozeMenu';

/** The menu triggers sit in the pill's row beside its own buttons (42 px, 44 on a phone). */
const BUTTON = 'flex h-9 w-[42px] items-center justify-center rounded-full text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-expanded:bg-[var(--hover)] max-md:h-11 max-md:w-11';
/** The pill sits at the bottom, so the menus its nodes open go up. */
const MENUS_UP = '[&_[role=menu]]:!top-auto [&_[role=menu]]:bottom-12';
const KICK = 'px-3 pb-0.5 pt-2 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

/** The Move menu of a selection: Inbox or Updates for Inbox mail, the folders when the threads share an account, and Spam. */
function MoveSelection({ rows, place, ids }: { rows: readonly ThreadRow[]; place: Place; ids: readonly string[] }) {
  const accounts = new Set(rows.map((r) => r.account));
  const account = accounts.size === 1 ? (rows[0]?.account ?? '') : '';
  const folders = useMailAccountsStore((s) => (account ? s.folders[account] : undefined));
  useEffect(() => {
    if (account && !folders) void useMailAccountsStore.getState().loadFolders(account);
  }, [account, folders]);
  const inboxOnly = rows.every((r) => r.inbox);
  return (
    <Dropdown
      up
      trigger={(open, toggle) => (
        <button type="button" aria-label="Move" title="Move" aria-haspopup="menu" aria-expanded={open} onClick={toggle} className={BUTTON}>
          <LineIcon name="moveto" size={18} inherit />
        </button>
      )}
    >
      {(close) => (
        <>
          {inboxOnly ? (
            <>
              <p className={KICK}>Show in</p>
              {CHIPS.map((chip) => (
                <button
                  key={chip}
                  type="button"
                  role="menuitem"
                  className={ITEM}
                  onClick={() => {
                    close();
                    void applyBulk(ids, { action: 'chip', chip }, { verb: 'moved' });
                  }}
                >
                  {chipLabel(chip)}
                </button>
              ))}
            </>
          ) : null}
          {folders && account ? (
            <>
              <p className={KICK}>To a folder</p>
              {moveTargets(folders, account).map((folder) => (
                <button
                  key={folder.id}
                  type="button"
                  role="menuitem"
                  className={ITEM}
                  onClick={() => {
                    close();
                    void applyBulk(ids, { action: 'move', folder: folder.id }, { success: BULK_WORDS.move(folder.name), verb: 'moved' });
                  }}
                >
                  <LineIcon name={folder.role === 'archive' ? 'archive' : 'folder'} size={16} inherit />
                  {folder.name}
                </button>
              ))}
            </>
          ) : null}
          {place !== 'spam' ? (
            <button
              type="button"
              role="menuitem"
              className={ITEM}
              onClick={() => {
                close();
                void applyBulk(ids, { action: 'spam' }, { success: BULK_WORDS.move('Spam'), verb: 'moved to Spam' });
              }}
            >
              <LineIcon name="shield" size={16} inherit />
              Spam
            </button>
          ) : null}
        </>
      )}
    </Dropdown>
  );
}

export function MailSelectionPill({ rows, place }: { rows: readonly ThreadRow[]; place: Place }) {
  const ids = rows.map((r) => r.id);
  // Toasts sit above the pill while it is on screen, not on top of it (Frameer's toast reads --toast-offset).
  const shown = rows.length > 0;
  useEffect(() => {
    if (!shown) return;
    document.documentElement.style.setProperty('--toast-offset', '6rem');
    return () => void document.documentElement.style.removeProperty('--toast-offset');
  }, [shown]);
  const choices = barChoices(rows, place);
  const starred = rows.every((r) => r.flagged);
  const unread = rows.every((r) => r.unread);
  const waiting = rows.length > 0 && rows.every((r) => r.snoozedUntil !== '');
  // Offered when at least one selected thread may go; the server answers the others as not moved.
  const home = useMailAccountsStore((s) => rows.some((r) => canMoveHome(r, s.accounts)));
  const icon = (name: LineName) => <LineIcon name={name} size={18} inherit />;
  const actions: SelectionPillAction[] = [];
  if (choices.archive) {
    actions.push({
      id: 'archive',
      label: 'Archive',
      icon: icon('archive'),
      iconOnly: true,
      onClick: () => {
        void applyBulk(ids, { action: 'archive' }, { success: BULK_WORDS.archive, verb: 'archived' });
      },
    });
  }
  if (choices.inbox) {
    actions.push({
      id: 'inbox',
      label: 'Back to Inbox',
      icon: icon('inbox'),
      iconOnly: true,
      onClick: () => {
        void applyBulk(ids, { action: 'move', to: 'inbox' }, { success: BULK_WORDS.move('the Inbox'), verb: 'moved' });
      },
    });
  }
  if (choices.snooze) {
    actions.push({
      id: 'snooze',
      label: 'Snooze',
      node: (
        <SnoozeMenu
          snoozed={waiting}
          toolClass={BUTTON}
          onPick={(at, tz) => void applyBulk(ids, { action: 'snooze', until: at }, { success: BULK_WORDS.snooze(laterWords(at, nowIn(tz).date)), verb: 'snoozed' })}
          onWake={() => void applyBulk(ids, { action: 'snooze', until: null }, { success: BULK_WORDS.wake, verb: 'woken' })}
        />
      ),
    });
  }
  if (choices.move) actions.push({ id: 'move', label: 'Move', node: <MoveSelection rows={rows} place={place} ids={ids} /> });
  if (home) {
    actions.push({
      id: 'home',
      label: 'Move to Home mailbox',
      icon: icon('home'),
      iconOnly: true,
      onClick: () => {
        void applyBulk(ids, { action: 'home' }, { success: BULK_WORDS.home, verb: 'moved to the Home mailbox' });
      },
    });
  }
  actions.push(
    { id: 'star', label: 'Star', title: starred ? 'Starred: remove the star' : 'Star', icon: icon('star'), iconOnly: true, pressed: starred, onClick: () => void applyBulk(ids, { action: 'flags', flagged: !starred }, { verb: 'changed' }) },
    { id: 'unread', label: 'Unread', title: unread ? 'Unread: mark as read' : 'Mark as unread', icon: icon('mail'), iconOnly: true, pressed: unread, onClick: () => void applyBulk(ids, { action: 'flags', seen: unread }, { verb: 'changed' }) },
  );
  if (choices.trash) {
    actions.push({
      id: 'trash',
      label: 'Trash',
      icon: icon('trash'),
      iconOnly: true,
      danger: true,
      ruleBefore: true,
      onClick: () => {
        void applyBulk(ids, { action: 'trash' }, { success: BULK_WORDS.move('Trash'), verb: 'moved to Trash' });
      },
    });
  }
  return <SelectionPill count={rows.length} onClear={() => useMailSelectionStore.getState().clear()} actions={actions} label="Selected conversations" testId="selection-bar" className={MENUS_UP} />;
}
