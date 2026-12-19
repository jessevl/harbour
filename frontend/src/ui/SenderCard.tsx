/**
 * @file SenderCard.tsx
 * @description The small card on a sender's name or avatar in a thread. Hovering the name for 400 ms (desktop), or pressing it or reaching it with the keyboard and pressing Enter, opens it: avatar, name, address, which book has them ("Family book", "Only mine"; and "The de Vries home" for a member of a home) or "Not in your contacts" with Add to contacts (it asks which book when there is more than one), Write a mail (a new draft to them) and Search their mail (the search with From filled), as a row of icon-led actions under the person. Hover never moves the focus; a press moves it into the card, Escape closes it and gives the focus back, and leaving the card with the pointer closes it after a moment. It is drawn on the body at a fixed place so a scrolling pane does not clip it, and closes when the pane scrolls.
 * Used by: the thread header and the messages of a conversation.
 */
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { useNavigate } from '@tanstack/react-router';
import { toastError, toastSuccess } from '@frameer/components';
import type { Participant } from '@/api/mailTypes';
import { displayName } from '@/lib/mailSelect';
import { addSender, lookUpSender, type SenderKnown } from '@/lib/senderCard';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { SenderAvatar } from '@/ui/SenderAvatar';

/** How long the pointer rests on a name before the card opens, and how long it may be away from both before it closes. */
const HOVER_MS = 400;
const LEAVE_MS = 250;
const WIDTH = 288;

/** An action of the card: its icon in a round well above its words, so the three read as one row of things to do. */
const TILE = 'group flex min-h-16 flex-1 flex-col items-center justify-start gap-1 rounded-xl px-1 py-2 text-center text-[12px] leading-tight text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-sm:min-h-[4.5rem]';
const WELL = 'flex size-8 items-center justify-center rounded-full bg-[var(--paper-2)] text-[var(--ink-2)] group-hover:bg-[var(--paper)] group-hover:text-[var(--ink)]';

function Tile({ icon, children, onClick }: { icon: LineName; children: ReactNode; onClick: () => void }) {
  return (
    <button type="button" className={TILE} onClick={onClick}>
      <span className={WELL} aria-hidden="true">
        <LineIcon name={icon} size={17} />
      </span>
      {children}
    </button>
  );
}

function Card({ person, at, onClose, focusIn, panel }: { person: Participant; at: { left: number; top: number }; onClose: () => void; focusIn: boolean; panel: React.RefObject<HTMLDivElement | null> }) {
  const navigate = useNavigate();
  const [found, setFound] = useState<SenderKnown | null>(null);
  const [asking, setAsking] = useState(false);
  const [added, setAdded] = useState('');
  const name = displayName(person);
  useEffect(() => {
    let live = true;
    void lookUpSender(person.address).then((k) => live && setFound(k), () => live && setFound({ card: '', book: '', home: '', writable: [] }));
    return () => {
      live = false;
    };
  }, [person.address]);
  useEffect(() => {
    if (focusIn) panel.current?.querySelector<HTMLElement>('button')?.focus();
  }, [focusIn, panel, found]);

  const add = async (book: { id: string; label: string }) => {
    try {
      await addSender(book.id, person.name, person.address);
      setAdded(book.label);
      toastSuccess(`${name} is in ${book.label === 'Family book' ? 'the Family book' : 'your contacts'}.`);
    } catch {
      toastError('That could not be saved.');
    }
  };
  const go = (to: () => void) => () => {
    onClose();
    to();
  };
  const where = added || found?.book || '';
  return createPortal(
    <div
      ref={panel}
      role="dialog"
      aria-label={`${name}, contact card`}
      data-testid="sender-card"
      style={{ left: at.left, top: at.top, width: WIDTH }}
      className="fixed z-50 flex flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-3 shadow-[var(--shadow-pill)]"
    >
      <div className="flex items-center gap-3 px-0.5">
        <SenderAvatar person={person} initial={name.charAt(0).toUpperCase()} size={48} />
        <div className="min-w-0">
          <p className="truncate text-[15px] font-semibold text-[var(--ink)]">{name}</p>
          <p className="truncate text-[12.5px] text-[var(--ink-2)]" title={person.address}>{person.address}</p>
        </div>
      </div>
      <p className="flex items-start gap-1.5 self-start rounded-2xl bg-[var(--paper-2)] px-2.5 py-1.5 text-[12.5px] text-[var(--ink-2)]" data-testid="sender-card-book" aria-live="polite">
        <LineIcon name={where ? (found?.home && !added ? 'home' : where === 'Only mine' ? 'user' : 'people') : 'usercheck'} size={14} />
        {found === null ? 'Looking…' : where ? `${where === 'Only mine' ? 'In your own contacts' : 'In the Family book'}${found.home && !added ? ` · ${found.home}` : ''}` : 'Not in your contacts'}
      </p>
      {asking && found !== null && !where && found.writable.length > 1 ? (
        <div className="flex flex-col">
          {found.writable.map((book) => (
            <button key={book.id} type="button" className="flex h-9 w-full items-center gap-2 rounded-lg px-2.5 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-sm:h-11" onClick={() => void add(book)}>
              <LineIcon name="plus" size={15} />
              Add to {book.label}
            </button>
          ))}
        </div>
      ) : (
        <div className="flex gap-1 border-t border-[var(--line)] pt-2">
          {found !== null && !where && found.writable.length > 0 ? (
            <Tile
              icon="bookmarkadd"
              onClick={() => {
                const only = found.writable.length === 1 ? found.writable[0] : undefined;
                if (only) void add(only);
                else setAsking(true);
              }}
            >
              Add to contacts
            </Tile>
          ) : null}
          <Tile icon="fileedit" onClick={go(() => void navigate({ to: '/mail/compose', search: { to: `mailto:${person.address}` } }))}>
            Write a mail
          </Tile>
          <Tile icon="search" onClick={go(() => void navigate({ to: '/mail/search', search: { q: '', from: person.address } }))}>
            Search their mail
          </Tile>
        </div>
      )}
    </div>,
    document.body,
  );
}

/** Wraps a sender's name or avatar: hover, focus-and-Enter or a press opens their card. Yourself and an address-less sender open nothing. */
export function SenderCard({ person, children, label }: { person: Participant; children: ReactNode; label?: string }) {
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [at, setAt] = useState<{ left: number; top: number } | null>(null);
  const [focusIn, setFocusIn] = useState(false);
  const clear = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
  };
  const close = useCallback(() => {
    clear();
    setAt(null);
    setFocusIn(false);
  }, []);
  const open = (focus: boolean) => {
    clear();
    const rect = trigger.current?.getBoundingClientRect();
    if (!rect) return;
    const left = Math.min(Math.max(8, rect.left), window.innerWidth - WIDTH - 8);
    // Under the name, or above it when there is no room below.
    const top = rect.bottom + 6 + 230 > window.innerHeight ? Math.max(8, rect.top - 6 - 230) : rect.bottom + 6;
    setAt({ left, top });
    if (focus) setFocusIn(true);
  };
  useEffect(() => clear, []);
  useEffect(() => {
    if (!at) return;
    const key = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.stopPropagation();
      close();
      trigger.current?.focus();
    };
    const away = (event: MouseEvent) => {
      if (event.target instanceof Node && !trigger.current?.contains(event.target) && !panel.current?.contains(event.target)) close();
    };
    document.addEventListener('keydown', key, true);
    document.addEventListener('mousedown', away);
    window.addEventListener('scroll', close, true);
    return () => {
      document.removeEventListener('keydown', key, true);
      document.removeEventListener('mousedown', away);
      window.removeEventListener('scroll', close, true);
    };
  }, [at, close]);

  if (person.me || person.address === '') return <>{children}</>;
  const leave = () => {
    clear();
    timer.current = setTimeout(close, LEAVE_MS);
  };
  return (
    <span className="inline-flex" onPointerLeave={at ? leave : clear} onPointerEnter={at ? clear : undefined}>
      <button
        ref={trigger}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={at !== null}
        {...(label ? { 'aria-label': label } : {})}
        data-testid="sender-trigger"
        onPointerEnter={(event) => {
          if (event.pointerType === 'touch' || at) return;
          clear();
          timer.current = setTimeout(() => open(false), HOVER_MS);
        }}
        onClick={() => (at ? close() : open(true))}
        className="inline-flex rounded-md bg-transparent p-0 text-left max-md:min-h-11 max-md:min-w-11 max-md:items-center max-md:justify-center font-[inherit] text-inherit outline-none hover:underline focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      >
        {children}
      </button>
      {at ? <Card person={person} at={at} onClose={close} focusIn={focusIn} panel={panel} /> : null}
    </span>
  );
}
