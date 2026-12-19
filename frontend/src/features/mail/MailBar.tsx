/**
 * @file MailBar.tsx
 * @description What the open thread offers in the docked bar: Reply with a side menu for Reply and Reply all (R and A), then icons only: Forward (F), Archive (E), Snooze (pressed while the thread is snoozed; Wake now in its menu), Move (another chip, a folder, Spam, Trash, as the place allows), the star, Unread, Move to Home mailbox (only where the move is allowed) and a More menu with Mute or Unmute (M) and "Block {sender}…" (asked first; not in Sent or Drafts). The star and Unread are toggles that show the thread's state (aria-pressed and a filled button). Archive is optimistic with an Undo toast; a thread that is not in the Inbox offers Back to Inbox instead. An action that takes the thread out of the list tells the page through the store (mailLeave), which opens the next thread. Dropdown is the menu the bar and the selection pill share: drawn on the body, under its button or above it, never taller than the room there.
 * Used by: the mail page (through useMailTools); a phone has ThreadActionBar instead.
 */
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { ChromeIcon } from '@frameer/components';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import type { ThreadRow } from '@/api/mailTypes';
import { canReturnToInbox, type Place } from '@/lib/mailSelection';
import { useCanMoveHome } from '@/lib/useCanMoveHome';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailStore } from '@/stores/mailStore';
import { ICON, ITEM } from './barStyles';
import { useMenuFocus } from '@/ui/useMenuFocus';
import { menuPlace } from './menuPlace';
import { MoveMenu } from './MoveMenu';
import { RemindMenu } from './RemindMenu';
import { openRemindMenu } from './remindOpen';
import { SnoozeMenu } from './SnoozeMenu';
import { snoozeUntil } from './snoozeAt';
import { useStartDraft } from './replyStart';
import { askToBlock } from './askToBlock';
import { blockTarget } from '@/lib/mailBlock';

const PILL = 'inline-flex h-9 items-center whitespace-nowrap border border-[var(--line-2)] bg-[var(--paper)] text-[13.5px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const MENU = 'fixed z-50 min-w-[180px] overflow-y-auto rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]';

/** An icon button. `pressed` is given for the toggles, whose name stays the same while aria-pressed tells the state. */
export function ToolButton({ line, label, onClick, title, pressed }: { line: LineName; label: string; onClick?: () => void; title?: string; pressed?: boolean }) {
  return (
    <button type="button" onClick={onClick} title={title ?? label} aria-label={label} aria-pressed={pressed} className={ICON}>
      <LineIcon name={line} size={18} inherit />
    </button>
  );
}

/** A small menu under its button (or above it, `up`) that closes on Escape, on a click outside and after a choice, with the menu button's keys (useMenuFocus). */
export function Dropdown({ trigger, children, up = false }: { trigger: (open: boolean, toggle: () => void) => ReactNode; children: (close: () => void) => ReactNode; up?: boolean }) {
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState<CSSProperties>({});
  const box = useRef<HTMLSpanElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: () => setOpen(false), box, menu });
  // The bar's tool strip scrolls and clips its overflow, which hid a menu drawn inside it: the menu is drawn on the body, under its button.
  useLayoutEffect(() => {
    const rect = box.current?.getBoundingClientRect();
    if (open && rect) setAt(menuPlace(rect, up, { width: window.innerWidth, height: window.innerHeight }));
  }, [open, up]);
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (event.target instanceof Node && !box.current?.contains(event.target) && !menu.current?.contains(event.target)) setOpen(false);
    };
    const key = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('pointerdown', away);
    document.addEventListener('keydown', key);
    return () => {
      document.removeEventListener('pointerdown', away);
      document.removeEventListener('keydown', key);
    };
  }, [open]);
  return (
    <span ref={box} className="relative inline-flex">
      {trigger(open, () => setOpen((o) => !o))}
      {open
        ? createPortal(
            <div ref={menu} role="menu" className={MENU} style={at}>
              {children(() => setOpen(false))}
            </div>,
            document.body,
          )
        : null}
    </span>
  );
}

/** Reply, with the choice of Reply or Reply all on its side. */
function ReplyButton() {
  const start = useStartDraft();
  return (
    <Dropdown
      trigger={(open, toggle) => (
        <>
          <button type="button" onClick={() => void start('reply')} title="Reply (R)" className={`${PILL} gap-1.5 rounded-l-full pl-3 pr-2.5`}>
            <LineIcon name="reply" size={18} inherit />
            Reply
          </button>
          <button type="button" aria-label="Reply options" aria-haspopup="menu" aria-expanded={open} title="Reply or Reply all" onClick={toggle} className={`${PILL} -ml-px rounded-r-full pl-1.5 pr-2.5 aria-expanded:bg-[var(--paper-2)]`}>
            <ChromeIcon name="chevronDown" size={16} aria-hidden="true" />
          </button>
        </>
      )}
    >
      {(close) => (
        <>
          <button
            type="button"
            role="menuitem"
            className={ITEM}
            onClick={() => {
              close();
              void start('reply');
            }}
          >
            Reply
          </button>
          <button
            type="button"
            role="menuitem"
            className={ITEM}
            onClick={() => {
              close();
              void start('reply-all');
            }}
          >
            Reply all
          </button>
        </>
      )}
    </Dropdown>
  );
}

function MoreMenu({ thread, place, remind }: { thread: ThreadRow; place?: Place; remind: boolean }) {
  const sender = place === 'sent' || place === 'drafts' ? null : blockTarget(thread);
  return (
    <Dropdown
      trigger={(open, toggle) => (
        <button type="button" aria-label="More" title="More" aria-haspopup="menu" aria-expanded={open} onClick={toggle} className={ICON}>
          <LineIcon name="more" size={18} inherit />
        </button>
      )}
    >
      {(close) => (
        <>
          <button
            type="button"
            role="menuitem"
            className={ITEM}
            onClick={() => {
              close();
              void useMailStore.getState().setMuted(thread.id, !thread.muted);
            }}
          >
            {thread.muted ? 'Unmute this thread' : 'Mute this thread'}
          </button>
          {remind ? (
            <button
              type="button"
              role="menuitem"
              className={ITEM}
              onClick={() => {
                close();
                openRemindMenu(thread.id);
              }}
            >
              Remind me if no reply…
            </button>
          ) : null}
          {sender ? (
            <button
              type="button"
              role="menuitem"
              className={ITEM}
              onClick={() => {
                close();
                askToBlock(thread);
              }}
            >
              Block {sender.name}…
            </button>
          ) : null}
        </>
      )}
    </Dropdown>
  );
}

/** The buttons for one thread, in the bar's order. `place` is where the list is (Spam and Trash are left out of Move where they make no sense). */
export function ThreadButtons({ thread, place }: { thread: ThreadRow; place?: Place }) {
  const start = useStartDraft();
  const canHome = useCanMoveHome(thread);
  const folders = useMailAccountsStore((s) => s.folders[thread.account]);
  const canReturn = canReturnToInbox(thread, place, folders);
  // A reminder is for a thread whose newest message is the person's own.
  const sentLast = useMailStore((s) => s.detail?.thread.id === thread.id && s.detail.messages.at(-1)?.from.me === true);
  const flags = (change: { flagged?: boolean; seen?: boolean }) => void useMailStore.getState().setFlags(thread.id, change);
  return (
    <>
      <ReplyButton />
      <ToolButton line="forward" label="Forward" title="Forward (F)" onClick={() => void start('forward')} />
      {thread.inbox ? (
        <ToolButton
          line="archive"
          label="Archive"
          title="Archive (E)"
          onClick={() => void useMailStore.getState().archive(thread.id)}
        />
      ) : canReturn ? (
        <ToolButton
          line="inbox"
          label="Back to Inbox"
          onClick={() => void useMailStore.getState().move(thread.id, { to: 'inbox' })}
        />
      ) : null}
      {thread.inbox || thread.snoozedUntil ? <SnoozeMenu snoozed={thread.snoozedUntil !== ''} onPick={(at, tz) => snoozeUntil(thread.id, at, tz)} onWake={() => void useMailStore.getState().unsnooze(thread.id)} toolClass={ICON} /> : null}
      {sentLast ? <RemindMenu thread={thread.id} toolClass={ICON} /> : null}
      <MoveMenu thread={thread} place={place} toolClass={ICON} />
      <ToolButton line="star" label="Star" title={thread.flagged ? 'Starred' : 'Star'} pressed={thread.flagged} onClick={() => flags({ flagged: !thread.flagged })} />
      <ToolButton line="mail" label="Unread" title={thread.unread ? 'Unread: mark as read' : 'Mark as unread'} pressed={thread.unread} onClick={() => flags({ seen: thread.unread })} />
      {canHome ? (
        <ToolButton
          line="home"
          label="Move to Home mailbox"
          title="Move to Home mailbox"
          onClick={() => void useMailStore.getState().moveHome(thread.id)}
        />
      ) : null}
      <MoreMenu thread={thread} place={place} remind={sentLast} />
    </>
  );
}
