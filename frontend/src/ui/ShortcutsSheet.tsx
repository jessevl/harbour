/**
 * @file ShortcutsSheet.tsx
 * @description The `?` sheet: the keymap in groups (Everywhere, Go to, Mail, Calendar), set in columns on a wide window (whole groups per column, a split group's next part under its heading again, "Mail, continued") and one column on a narrow one, in a dialog that is never taller than the window (viewport minus margins) and scrolls inside, so no row is cut off at either end. Frameer's own sheet has no height limit (its modal grows with the list), so Harbour draws the frame itself and uses Frameer's `ShortcutList` for the keys.
 * Used by: the app shell (`?`).
 */
import { useEffect, useRef, useState } from 'react';
import { ShortcutList } from '@frameer/components';
import { useDialogKeys } from '@frameer/components/ui/useDialogKeys';
import type { ShortcutRow } from '@frameer/lib/shortcuts';
import { columnsOf, groupRows } from './shortcutGroups';

/** The column width and gap (px) of the sheet's groups; as many columns as fit the dialog. */
const COLUMN = 280;
const GAP = 40;

export function ShortcutsSheet({ rows, onClose }: { rows: readonly ShortcutRow[]; onClose: () => void }) {
  const dialog = useRef<HTMLDivElement>(null);
  useDialogKeys(dialog, true, onClose);
  const list = useRef<HTMLDivElement>(null);
  const [count, setCount] = useState(() => Math.max(1, Math.floor((Math.min(980, window.innerWidth - 32) - 48 + GAP) / (COLUMN + GAP))));
  useEffect(() => {
    const el = list.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const watch = () => setCount(Math.max(1, Math.floor((el.clientWidth + GAP) / (COLUMN + GAP))));
    watch();
    const seen = new ResizeObserver(watch);
    seen.observe(el);
    return () => seen.disconnect();
  }, []);
  const columns = columnsOf(groupRows(rows), count);
  return (
    <div className="fixed inset-0 z-[260] flex items-center justify-center bg-black/30 p-4 backdrop-blur-[3px]" onClick={onClose}>
      <div
        ref={dialog}
        role="dialog"
        aria-modal="true"
        aria-label="Keyboard shortcuts"
        data-testid="shortcuts-sheet"
        onClick={(e) => e.stopPropagation()}
        className="relative flex max-h-[calc(100dvh-2rem)] w-full max-w-[min(980px,100%)] flex-col rounded-xl border border-[var(--color-border-subtle)] bg-[var(--color-surface-secondary)] shadow-2xl shadow-black/20 dark:shadow-black/40"
      >
        <div className="flex flex-shrink-0 items-center justify-between px-6 pb-2 pt-5">
          <h2 className="text-[10px] font-bold uppercase tracking-widest text-[var(--color-text-tertiary)]">Keyboard shortcuts</h2>
          <button type="button" onClick={onClose} aria-label="Close" className="flex h-7 w-7 items-center justify-center rounded-full bg-[var(--color-surface-tertiary)] text-[var(--color-text-secondary)] outline-none hover:bg-[var(--color-surface-hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            <span aria-hidden="true">×</span>
          </button>
        </div>
        <div data-testid="shortcut-list" className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-6 pb-3">
          <div ref={list} className="flex items-start" style={{ gap: GAP }} data-testid="shortcut-columns">
            {columns.map((column, i) => (
              <div key={i} data-testid="shortcut-column" className="min-w-0 flex-1">
                {column.map(({ title, group, rows: part }) => (
                  <section key={title} aria-label={title} className="mb-4">
                    <h3 className="pb-1 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{title}</h3>
                    <ShortcutList rows={part} caption={title} testId={`shortcut-list-${group}${title === group ? '' : '-continued'}`} />
                  </section>
                ))}
              </div>
            ))}
          </div>
        </div>
        <p className="flex-shrink-0 px-6 pb-4 pt-1 text-[12.5px] text-[var(--ink-2)]">Shortcuts do nothing while you are typing in a field.</p>
      </div>
    </div>
  );
}
