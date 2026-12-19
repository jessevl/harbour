/**
 * @file DropHint.tsx
 * @description The pill at the window's foot that says what dropping here would do ("Move to Receipts", "This folder is in another account"), and the guard rails of a drag: text is not selected while it goes on, and a drag that never ended (its source was removed, so no `dragend` came) is closed after two quiet seconds.
 *
 * Rendered once, in the root layout.
 * Used by: RootLayout.
 */
import { useEffect } from 'react';
import { useDragStore } from '@/stores/dragStore';

/** A drag with no event for this long is over. */
const STALE_MS = 2000;

export function DropHint() {
  const dragging = useDragStore((s) => s.payload !== null);
  const target = useDragStore((s) => s.target);

  useEffect(() => {
    if (!dragging) return;
    let last = Date.now();
    const touch = () => {
      last = Date.now();
    };
    const end = () => useDragStore.getState().end();
    const noSelect = (event: Event) => event.preventDefault();
    document.body.style.userSelect = 'none';
    document.addEventListener('selectstart', noSelect);
    window.addEventListener('dragover', touch);
    // Targets stop the drop, so a drop that reaches the window is "somewhere else in the app".
    window.addEventListener('drop', end);
    window.addEventListener('dragend', end);
    const timer = setInterval(() => {
      if (Date.now() - last > STALE_MS) end();
    }, 500);
    return () => {
      clearInterval(timer);
      document.body.style.userSelect = '';
      document.removeEventListener('selectstart', noSelect);
      window.removeEventListener('dragover', touch);
      window.removeEventListener('drop', end);
      window.removeEventListener('dragend', end);
    };
  }, [dragging]);

  if (!dragging || !target) return null;
  return (
    <div role="status" aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-24 z-[320] flex justify-center">
      <span data-testid="drop-hint" className={`rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-4 py-2 text-sm font-medium shadow-[var(--shadow-pill)] ${target.refused ? 'text-[var(--ink-2)]' : 'text-[var(--ink)]'}`}>
        {target.hint}
      </span>
    </div>
  );
}
