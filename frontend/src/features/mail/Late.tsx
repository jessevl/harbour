/**
 * @file Late.tsx
 * @description What mail shows while nothing has arrived: nothing for the first 200 ms, so an answer that comes quickly never flashes a placeholder, then plain placeholder rows (`--paper-3` bars, no shimmer) for a list, or the panel's words.
 * Used by: the thread list and the thread pane.
 */
import { useEffect, useState, type ReactNode } from 'react';

/** How long a screen may stay empty before it says it is loading. */
const LATE_MS = 200;

/** Renders its children only once it has been on screen for 200 ms. */
export function Late({ children }: { children: ReactNode }) {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), LATE_MS);
    return () => clearTimeout(timer);
  }, []);
  return late ? children : null;
}

/** Placeholder rows the height of a list's first rows; screen readers hear `label`. */
export function PlaceholderRows({ label, count = 6 }: { label: string; count?: number }) {
  return (
    <Late>
      <div role="status" className="flex flex-col gap-1.5 pt-1.5" data-testid="placeholder-rows">
        <span className="sr-only">{label}</span>
        <ul aria-hidden="true" className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
          {Array.from({ length: count }, (_, i) => (
            <li key={i} className="flex items-start gap-3 border-b border-[var(--line)] py-3 pl-3.5 pr-3 last:border-b-0">
              <span className="h-[34px] w-[34px] flex-shrink-0 rounded-full bg-[var(--paper-3)]" />
              <span className="flex min-w-0 flex-1 flex-col gap-2 pt-1">
                <span className="h-3 w-2/5 rounded-full bg-[var(--paper-3)]" />
                <span className="h-3 w-4/5 rounded-full bg-[var(--paper-3)]" />
              </span>
            </li>
          ))}
        </ul>
      </div>
    </Late>
  );
}
