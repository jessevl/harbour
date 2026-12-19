/**
 * @file MoreSection.tsx
 * @description A collapsed "More" at the foot of an event panel: the rarely needed rows (time zone, travel, repeat, show as, free and busy, find a time) stay one line until opened, which says in a few words what is set inside ("Every week · Leave 08:15"). Open state is kept while the panel stays on the same event. Opening it by hand scrolls the new rows into view above the panel's sticky footer, so nothing ends half hidden behind it.
 * Used by: the event panel and the new-event panel.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';

/** The sticky footer's height and a little air: what the opened rows are scrolled clear of. */
const FOOTER_CLEARANCE = 80;

export function MoreSection({ summary, openWhen = false, children }: { summary: string; /** Opens it while true (a tick of the car opens the free and busy it answers with). */ openWhen?: boolean; children: ReactNode }) {
  const [opened, setOpened] = useState(false);
  const open = opened || openWhen;
  const setOpen = setOpened;
  const section = useRef<HTMLElement>(null);
  // Only a press of the button scrolls: an event opened with More already open, or the car's tick, leaves the panel where it is.
  const pressed = useRef(false);
  useEffect(() => {
    if (!opened || !pressed.current) return;
    pressed.current = false;
    const calm = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    section.current?.scrollIntoView?.({ block: 'nearest', behavior: calm ? 'auto' : 'smooth' });
  }, [opened]);
  return (
    <section ref={section} aria-label="More options" className="flex flex-col gap-4" style={{ scrollMarginBottom: FOOTER_CLEARANCE }}>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => {
          pressed.current = !open;
          setOpen(!open);
        }}
        className="flex h-9 items-center gap-2 rounded-full px-1 text-left text-[13px] font-medium text-[var(--ink-2)] outline-none hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11"
      >
        <LineIcon name={open ? 'chevrondown' : 'chevronright'} size={14} className="flex-shrink-0" />
        <span>More options</span>
        {summary && !open ? <span className="min-w-0 truncate font-normal">{summary}</span> : null}
      </button>
      {open ? children : null}
    </section>
  );
}
