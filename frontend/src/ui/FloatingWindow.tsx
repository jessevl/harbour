/**
 * @file FloatingWindow.tsx
 * @description A window docked at the bottom right of the stage, over whatever screen is open: a title bar with Minimise (down to a 44 px bar), Expand and Close, and the content below it. 560 px wide and up to 80 % of the height; the content stays mounted while minimised, so what is being written is not lost. There is only ever one (composeWindowStore), so there is no stack. Escape minimises it (unless something inside it takes the Escape first: a menu, a list of suggestions, a picker). The focus goes back to what opened the window when it is minimised (to the Restore button when that is gone) and when it closes; Restore puts it back where it was in the content. Starts in Harbour; it moves to Frameer if a second app needs it.
 * Used by: the compose window.
 */
import { popupOpen } from './popupOpen';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ChromeIcon } from '@frameer/components';

const HEAD_BUTTON = 'flex h-8 w-8 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const FOCUSABLE = '[contenteditable="true"],input:not([disabled]),textarea:not([disabled]),button:not([disabled]),[tabindex]:not([tabindex="-1"])';

interface Props {
  title: string;
  minimised: boolean;
  onMinimise: () => void;
  onExpand: () => void;
  onClose: () => void;
  children: ReactNode;
}

const isOutside = (el: Element | null, section: HTMLElement | null): el is HTMLElement => el instanceof HTMLElement && el !== document.body && !section?.contains(el);

export function FloatingWindow({ title, minimised, onMinimise, onExpand, onClose, children }: Props) {
  const section = useRef<HTMLElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  // What had the focus as the window opened, read before anything in it can take the focus (a field with autofocus).
  const [first] = useState(() => (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null));
  /** What had the focus before it came into the window: it gets it back. */
  const opener = useRef<HTMLElement | null>(first);
  /** Where the focus was in the content, for Restore. */
  const last = useRef<HTMLElement | null>(null);
  const restoring = useRef(false);

  useEffect(() => {
    const el = section.current;
    const onIn = (event: FocusEvent) => {
      const from = event.relatedTarget instanceof HTMLElement ? event.relatedTarget : null;
      if (isOutside(from, el)) opener.current = from;
      if (event.target instanceof HTMLElement && content.current?.contains(event.target)) last.current = event.target;
    };
    el?.addEventListener('focusin', onIn);
    return () => {
      el?.removeEventListener('focusin', onIn);
      // Closed (or sent) with the focus in the window: it goes back to what opened it.
      const active = document.activeElement;
      if ((active === null || active === document.body || el?.contains(active)) && opener.current?.isConnected) opener.current.focus();
    };
  }, []);

  // Restore puts the focus back in the content, where it was (else on the first field), once the content is shown again.
  useEffect(() => {
    if (minimised || !restoring.current) return;
    restoring.current = false;
    const target = last.current?.isConnected ? last.current : content.current?.querySelector<HTMLElement>(FOCUSABLE);
    target?.focus();
  }, [minimised]);

  const minimise = () => {
    onMinimise();
    if (opener.current?.isConnected) opener.current.focus();
    else toggle.current?.focus();
  };
  const restore = () => {
    restoring.current = true;
    onMinimise();
  };

  return (
    <section
      ref={section}
      role="dialog"
      aria-label={title}
      aria-modal="false"
      data-testid="floating-window"
      data-minimised={minimised ? 'true' : 'false'}
      onKeyDown={(event) => {
        // An Escape taken inside (a menu, a link field, the recipient suggestions) or an open popup in the window comes first.
        if (event.key !== 'Escape' || minimised || event.defaultPrevented) return;
        if (popupOpen(section.current)) return;
        event.preventDefault();
        minimise();
      }}
      className={`fixed bottom-0 right-6 z-40 flex w-[560px] max-w-[calc(100vw-48px)] flex-col overflow-hidden rounded-t-[var(--radius-list)] border border-b-0 border-[var(--line-2)] bg-[var(--paper)] shadow-[var(--shadow-pill)] ${minimised ? 'h-11' : 'h-[80vh]'}`}
    >
      <header className="flex h-11 flex-shrink-0 items-center gap-1 border-b border-[var(--line)] bg-[var(--paper-2)] pl-4 pr-2">
        <h2 className="min-w-0 flex-1 truncate text-[13.5px] font-semibold text-[var(--ink)]">{title}</h2>
        <button ref={toggle} type="button" aria-label={minimised ? 'Restore' : 'Minimise'} title={minimised ? 'Restore (C)' : 'Minimise (Escape)'} onClick={minimised ? restore : minimise} className={HEAD_BUTTON}>
          {minimised ? <ChromeIcon name="chevronDown" size={16} className="rotate-180" /> : <ChromeIcon name="minus" size={16} />}
        </button>
        <button type="button" aria-label="Expand" title="Expand to the page" onClick={onExpand} className={HEAD_BUTTON}>
          <ChromeIcon name="externalLink" size={16} />
        </button>
        <button type="button" aria-label="Close" title="Close (the draft is kept)" onClick={onClose} className={HEAD_BUTTON}>
          <ChromeIcon name="close" size={16} />
        </button>
      </header>
      <div ref={content} hidden={minimised} className="flex min-h-0 flex-1 flex-col">
        {children}
      </div>
    </section>
  );
}
