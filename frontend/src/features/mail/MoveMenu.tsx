/**
 * @file MoveMenu.tsx
 * @description The thread bar's Move menu: the Inbox or Updates for a thread in the Inbox with "Always for this sender", which makes a rule (only for a thread that is in the Inbox); the account's Archive and own folders; "Move to Home mailbox" under them where it is allowed; Spam and Trash (Spam not in Sent, Drafts or Spam; Trash not in Trash), each with Undo in its toast. Each is done at the provider; moving to a folder takes the thread out of the Inbox, and the page opens the next thread.
 * Used by: the thread's buttons (MailBar).
 */
import { useEffect, useRef, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { CHIPS, type ThreadRow } from '@/api/mailTypes';
import { chipLabel, moveTargets } from '@/lib/mailSelect';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useCanMoveHome } from '@/lib/useCanMoveHome';
import type { Place } from '@/lib/mailSelection';
import { useMailStore } from '@/stores/mailStore';
import { useMenuFocus } from '@/ui/useMenuFocus';
import { menuPortal, useMenuAt } from './useMenuAt';

const ITEM = 'flex h-9 w-full items-center gap-2 rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
import { useShortcut } from '@/lib/shortcuts';
const KICK = 'px-3 pb-0.5 pt-2 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

export function MoveMenu({ thread, place, toolClass }: { thread: ThreadRow; place?: Place; toolClass: string }) {
  const [open, setOpen] = useState(false);
  const [always, setAlways] = useState(false);
  const canHome = useCanMoveHome(thread);
  const folders = useMailAccountsStore((s) => s.folders[thread.account]);
  useEffect(() => {
    if (open && !folders) void useMailAccountsStore.getState().loadFolders(thread.account);
  }, [open, folders, thread.account]);
  const current = thread.chip === 'updates' ? 'updates' : 'inbox';
  const close = () => {
    setOpen(false);
    setAlways(false);
  };
  const box = useRef<HTMLSpanElement>(null);
  useShortcut('mail.move', () => setOpen(true));
  const { menu, at } = useMenuAt(open, box);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: close, box, menu });
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (event.target instanceof Node && !box.current?.contains(event.target) && !menu.current?.contains(event.target)) close();
    };
    document.addEventListener('pointerdown', away);
    return () => document.removeEventListener('pointerdown', away);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  return (
    <span ref={box} className="relative">
      <button type="button" aria-haspopup="menu" aria-expanded={open} aria-label="Move" title="Move" onClick={() => setOpen((o) => !o)} className={toolClass}>
        <LineIcon name="moveto" size={18} inherit />
      </button>
      {open ? (
        menuPortal(
        <div ref={menu} style={at} role="menu" aria-label="Move this thread" className="fixed z-50 min-w-[230px] overflow-y-auto rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]" data-testid="move-menu">
          {thread.inbox ? (
            <>
              <p className={KICK}>Show in</p>
              {CHIPS.map((chip) => (
                <button
                  key={chip}
                  type="button"
                  role="menuitemradio"
                  aria-checked={current === chip}
                  onClick={() => {
                    const remember = always;
                    close();
                    void useMailStore.getState().moveChip(thread.id, chip, remember);
                  }}
                  className={ITEM}
                >
                  <span className="flex-1">{chipLabel(chip)}</span>
                  {current === chip ? <span className="text-[12px] text-[var(--ink-2)]">now</span> : null}
                </button>
              ))}
              <label className="flex h-9 items-center gap-2 px-3 text-[13px] text-[var(--ink)]">
                <input type="checkbox" checked={always} onChange={(event) => setAlways(event.target.checked)} />
                Always for this sender
              </label>
            </>
          ) : null}
          <p className={KICK}>To a folder</p>
          {(folders ? moveTargets(folders, thread.account) : []).map((folder) => (
            <button
              key={folder.id}
              type="button"
              role="menuitem"
              onClick={() => {
                close();
                void useMailStore.getState().move(thread.id, { folder: folder.id, name: folder.name });
              }}
              className={ITEM}
            >
              <LineIcon name={folder.role === 'archive' ? 'archive' : 'folder'} size={16} inherit />
              {folder.name}
            </button>
          ))}
          {canHome ? (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                close();
                void useMailStore.getState().moveHome(thread.id);
              }}
              className={ITEM}
            >
              <LineIcon name="home" size={16} inherit />
              Move to Home mailbox
            </button>
          ) : null}
          {(['spam', 'trash'] as const).filter((to) => (to === 'spam' ? place !== 'sent' && place !== 'drafts' && place !== 'spam' : place !== 'trash')).map((to) => (
            <button
              key={to}
              type="button"
              role="menuitem"
              onClick={() => {
                close();
                void useMailStore.getState().move(thread.id, { to });
              }}
              className={ITEM}
            >
              <LineIcon name={to === 'spam' ? 'shield' : 'trash'} size={16} inherit />
              {to === 'spam' ? 'Spam' : 'Trash'}
            </button>
          ))}
        </div>)
      ) : null}
    </span>
  );
}
