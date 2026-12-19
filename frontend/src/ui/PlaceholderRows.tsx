/**
 * @file PlaceholderRows.tsx
 * @description The stand-in for a list that has nothing yet: plain `--paper-3` bars (no shimmer) the height of the rows to come, drawn only after `delay` milliseconds (200 by default) so a screen that fills at once never flashes them. The frame around it is always drawn; this fills the place where rows will go, with the words for assistive technology.
 * Used by: the router's pending screen and the screens that load their first rows (calendar, contacts).
 */
import { useEffect, useState } from 'react';

interface Props {
  /** How many bars. */
  rows?: number;
  /** Height of one bar, in px (44 on a phone, where a row is a touch target). */
  rowHeight?: number;
  /** Milliseconds to wait before drawing; 0 draws at once. */
  delay?: number;
  /** What the screen is doing, for screen readers ("Loading the calendar"). */
  label: string;
}

export function PlaceholderRows({ rows = 6, rowHeight = 44, delay = 200, label }: Props) {
  const [shown, setShown] = useState(delay === 0);
  useEffect(() => {
    if (delay === 0) return;
    const timer = window.setTimeout(() => setShown(true), delay);
    return () => window.clearTimeout(timer);
  }, [delay]);
  return (
    <div role="status" aria-busy="true" aria-label={label} data-testid="placeholder-rows" className="flex flex-col gap-2 px-[22px] py-4">
      {shown
        ? Array.from({ length: rows }, (_, index) => <span key={index} aria-hidden="true" className="block w-full rounded-[10px] bg-[var(--paper-3)]" style={{ height: rowHeight }} />)
        : null}
    </div>
  );
}
