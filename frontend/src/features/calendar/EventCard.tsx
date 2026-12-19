/**
 * @file EventCard.tsx
 * @description The anchored card an event opens in on the desktop's day and week grid: about 360 px wide, next to the event's block on the side with room and level with its top, kept inside the grid area (cardPlace), so the week keeps its full width and every column stays visible except where the card sits, and the toolbar and the day labels are never covered. It holds the event panel in its slim form (title, calendar, time, people, place, video call, guests and the actions) and "More options" grows it into the full sheet. Escape (the panel's own key) and a press outside close it; focus goes into the card when it opens and back to the block when Escape or Close closes it. A press on another block is that block's own click (it opens its card).
 * It is a labelled group, not a dialog: the keymap leaves the keys of a dialog alone, and Copy, Paste and Undo must work on the open event.
 * Used by: the calendar page.
 */
import { useEffect, useLayoutEffect, useRef, type ReactNode, type RefObject } from 'react';
import { ChromeIcon } from '@frameer/components';
import { CARD_WIDTH, cardPlace, type Box } from './cardPlace';

interface Props {
  /** The event's key: its block is what the card sits beside. */
  eventKey: string;
  /** The grid's scroll container: the area the card stays inside. */
  scroller: RefObject<HTMLElement | null>;
  label: string;
  /** Closes the card (Close, a press outside, Escape through the panel); `viaKey` is true when focus should go back to the block. */
  onClose: (viaKey: boolean) => void;
  children: ReactNode;
}

/** What a press on these is not a press "outside": the menus, pickers and lists the card's own fields open (drawn outside it), dialogs, the toast, and another block (its click decides). */
const KEEP = "[data-floating-panel], [role='listbox'], [role='menu'], [role='dialog'], [data-testid='toast'], [data-testid='send-change'], [data-testid='event-block']";

/** The part of the grid the card may take: under the day header and the all-day row, above the Family band, inside the scroller. */
function areaOf(scroller: HTMLElement): Box {
  const box = scroller.getBoundingClientRect();
  const allDay = scroller.querySelector('[role="group"][aria-label="All day"]')?.getBoundingClientRect();
  const band = scroller.querySelector('[role="group"][aria-label="Family"]')?.getBoundingClientRect();
  // A toast floats above the band; the card keeps clear of it while it shows instead of hiding its actions.
  const toast = document.querySelector('[data-testid="toast"]')?.getBoundingClientRect();
  const foot = band && band.top > box.top ? band.top : box.bottom;
  return { left: box.left, right: box.right, top: Math.max(box.top, allDay?.bottom ?? box.top), bottom: toast && toast.top > box.top ? Math.min(foot, toast.top - 8) : foot };
}

/** The selected block (its first part, for an event over midnight). */
function blockOf(key: string): Box | null {
  const el = document.querySelector(`[data-testid="event-block"][data-key="${CSS.escape(key)}"]`);
  const box = el?.getBoundingClientRect();
  return box ? { left: box.left, right: box.right, top: box.top, bottom: box.bottom } : null;
}

export function EventCard({ eventKey, scroller, label, onClose, children }: Props) {
  const root = useRef<HTMLDivElement>(null);
  const last = useRef<Box | null>(null);

  // Placed before paint, and again when the grid scrolls, the window changes or the card's content grows.
  useLayoutEffect(() => {
    const card = root.current;
    const grid = scroller.current;
    if (!card || !grid) return undefined;
    const place = () => {
      const block = blockOf(eventKey) ?? last.current;
      if (!block) return;
      last.current = block;
      card.style.maxHeight = 'none';
      const spot = cardPlace(block, areaOf(grid), card.offsetHeight);
      card.style.left = `${Math.round(spot.left)}px`;
      card.style.top = `${Math.round(spot.top)}px`;
      card.style.maxHeight = `${Math.round(spot.maxHeight)}px`;
      card.dataset.side = spot.side;
    };
    place();
    // After the first placement the card glides when a toast comes or goes (not on opening, and not for people who asked for less motion).
    const glide = requestAnimationFrame(() => {
      if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) card.style.transition = 'top 150ms ease, max-height 150ms ease';
    });
    let frame = 0;
    const later = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(place);
    };
    const observer = new ResizeObserver(later);
    observer.observe(card);
    observer.observe(grid);
    // Toasts come and go as elements of the page.
    const toasts = new MutationObserver(later);
    toasts.observe(document.body, { childList: true, subtree: true });
    grid.addEventListener('scroll', later, { passive: true });
    window.addEventListener('resize', later);
    return () => {
      cancelAnimationFrame(frame);
      cancelAnimationFrame(glide);
      observer.disconnect();
      toasts.disconnect();
      grid.removeEventListener('scroll', later);
      window.removeEventListener('resize', later);
    };
  }, [eventKey, scroller]);

  // Focus goes into the card; Tab then walks its fields.
  useEffect(() => {
    root.current?.focus({ preventScroll: true });
  }, [eventKey]);

  // While a block is dragged the card steps aside (it may sit over the column the block is going to) and comes back when the drag ends or is dropped.
  useEffect(() => {
    const card = root.current;
    if (!card) return undefined;
    const hide = () => {
      card.style.visibility = 'hidden';
    };
    const show = () => {
      card.style.visibility = '';
    };
    document.addEventListener('dragstart', hide, true);
    for (const type of ['dragend', 'drop', 'pointerup']) document.addEventListener(type, show, true);
    return () => {
      document.removeEventListener('dragstart', hide, true);
      for (const type of ['dragend', 'drop', 'pointerup']) document.removeEventListener(type, show, true);
    };
  }, []);

  // A press outside closes it.
  useEffect(() => {
    const down = (event: PointerEvent) => {
      const target = event.target instanceof Element ? event.target : null;
      if (!target || root.current?.contains(target) || target.closest(KEEP)) return;
      onClose(false);
    };
    document.addEventListener('pointerdown', down, true);
    return () => document.removeEventListener('pointerdown', down, true);
  }, [onClose]);

  return (
    <div
      ref={root}
      role="group"
      aria-label={`Event: ${label}`}
      tabIndex={-1}
      data-testid="event-card"
      className="fixed z-40 flex flex-col overflow-y-auto overscroll-contain rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] shadow-[var(--shadow-float)] outline-none"
      style={{ width: CARD_WIDTH, left: 0, top: 0 }}
    >
      <button type="button" aria-label="Close" title="Close (Escape)" onClick={() => onClose(true)} className="absolute right-2 top-2 z-20 flex h-8 w-8 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <ChromeIcon name="close" size={16} />
      </button>
      {children}
    </div>
  );
}
