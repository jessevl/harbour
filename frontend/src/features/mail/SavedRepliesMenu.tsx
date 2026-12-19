/**
 * @file SavedRepliesMenu.tsx
 * @description "Insert a saved reply" in the compose toolbar: a menu button (Enter, Space or ArrowDown opens it, with the menu button's keys from useMenuFocus) listing the person's own saved replies and then the Home mailbox's shared ones, each with the start of its text; choosing one inserts it where the cursor was, rich text kept (read through the compose set, as a paste is), and puts the focus back in the text. "Manage saved replies…" opens the Saved replies page. The replies are read once per session, when a mail is first written (stores/savedReplyStore).
 * Used by: ComposeToolbar.
 */
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react';
import { createPortal } from 'react-dom';
import { useNavigate } from '@tanstack/react-router';
import { Transforms, type BaseSelection } from 'slate';
import { ReactEditor, useSlateStatic } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import type { SavedReply } from '@/api/mailSavedApi';
import { useSavedReplyStore } from '@/stores/savedReplyStore';
import { useMenuFocus } from '@/ui/useMenuFocus';
import { menuPlace } from './menuPlace';
import { insertRich, liveSelection } from '@/ui/rich/richEditor';

const MENU = 'fixed z-[70] w-[min(320px,90vw)] overflow-y-auto rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]';
const ITEM = 'flex w-full flex-col rounded-md px-3 py-1.5 text-left outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const KICKER = 'px-3 pb-0.5 pt-2 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

function ReplyItem({ reply, onPick }: { reply: SavedReply; onPick: (reply: SavedReply) => void }) {
  return (
    <button type="button" role="menuitem" className={ITEM} onClick={() => onPick(reply)}>
      <span className="truncate text-[13.5px] font-medium text-[var(--ink)]">{reply.name}</span>
      <span className="truncate text-[12.5px] text-[var(--ink-2)]">{reply.body.text.replace(/\s+/g, ' ')}</span>
    </button>
  );
}

export function SavedRepliesMenu({ className }: { className: string }) {
  const editor = useSlateStatic();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState<CSSProperties>({});
  const box = useRef<HTMLSpanElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const saved = useRef<BaseSelection>(null);
  const replies = useSavedReplyStore((s) => s.replies);
  const failed = useSavedReplyStore((s) => s.failed);
  const loaded = useSavedReplyStore((s) => s.loaded);

  useEffect(() => {
    void useSavedReplyStore.getState().load();
  }, []);

  const show = () => {
    // The menu takes the focus, and with it the editor's selection: it is kept to insert there.
    saved.current = liveSelection(editor);
    setOpen(true);
  };
  useMenuFocus({ open, onOpen: show, onClose: () => setOpen(false), box, menu });

  useLayoutEffect(() => {
    const rect = box.current?.getBoundingClientRect();
    if (open && rect) setAt(menuPlace(rect, false, { width: window.innerWidth, height: window.innerHeight }));
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (event.target instanceof Node && !box.current?.contains(event.target) && !menu.current?.contains(event.target)) setOpen(false);
    };
    document.addEventListener('pointerdown', away);
    return () => document.removeEventListener('pointerdown', away);
  }, [open]);

  const pick = (reply: SavedReply) => {
    setOpen(false);
    if (saved.current) Transforms.select(editor, saved.current);
    insertRich(editor, reply.body.html);
    // After the menu gave the focus back to its button.
    setTimeout(() => ReactEditor.focus(editor), 0);
  };
  const mine = replies.filter((r) => !r.shared);
  const shared = replies.filter((r) => r.shared);

  return (
    <span ref={box} className="inline-flex">
      <button
        type="button"
        aria-label="Insert a saved reply"
        title="Insert a saved reply"
        aria-haspopup="menu"
        aria-expanded={open}
        onMouseDown={(event) => {
          // Keep the editor's selection, as the other tools do.
          event.preventDefault();
          if (open) setOpen(false);
          else show();
        }}
        onKeyDown={(event) => {
          if (event.key !== 'Enter' && event.key !== ' ') return;
          event.preventDefault();
          if (open) setOpen(false);
          else show();
        }}
        className={className}
      >
        <ChromeIcon name="stickyNote" size={18} aria-hidden="true" />
      </button>
      {open
        ? createPortal(
            <div ref={menu} role="menu" aria-label="Saved replies" className={MENU} style={at} data-testid="saved-replies-menu">
              {failed ? <p className="px-3 py-2 text-[13px] text-[var(--ink-2)]">The saved replies could not be loaded.</p> : null}
              {loaded && !failed && replies.length === 0 ? <p className="px-3 py-2 text-[13px] text-[var(--ink-2)]">No saved replies yet. Write one on the Saved replies page.</p> : null}
              {mine.length > 0 ? (
                <div role="group" aria-label="Yours">
                  <p aria-hidden="true" className={KICKER}>
                    Yours
                  </p>
                  {mine.map((reply) => (
                    <ReplyItem key={reply.id} reply={reply} onPick={pick} />
                  ))}
                </div>
              ) : null}
              {shared.length > 0 ? (
                <div role="group" aria-label="Home mailbox">
                  <p aria-hidden="true" className={KICKER}>
                    Home mailbox
                  </p>
                  {shared.map((reply) => (
                    <ReplyItem key={reply.id} reply={reply} onPick={pick} />
                  ))}
                </div>
              ) : null}
              <div className="my-1 h-px bg-[var(--line)]" />
              <button
                type="button"
                role="menuitem"
                className="flex h-9 w-full items-center rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                onClick={() => {
                  setOpen(false);
                  void navigate({ to: '/mail/replies' });
                }}
              >
                Manage saved replies…
              </button>
            </div>,
            document.body,
          )
        : null}
    </span>
  );
}
