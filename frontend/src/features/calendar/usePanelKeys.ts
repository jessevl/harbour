/**
 * @file usePanelKeys.ts
 * @description The keys of an event panel: Escape and Cmd/Ctrl+Enter. Escape works wherever focus is, so after clicking a block in the grid it still reaches the panel; keys meant for a dialog, a menu or the typed-entry card on top are left to them.
 * Used by: the event panel and the new event panel.
 */
import { useEffect, useRef, type RefObject } from 'react';

/** Things drawn over the stage that take Escape for themselves. */
const OVER = '[role="dialog"],[role="listbox"],[role="menu"],[data-testid="chip-entry"]';

export function usePanelKeys(root: RefObject<HTMLElement | null>, keys: { onEscape: () => void; onSubmit: () => void }): void {
  const latest = useRef(keys);
  useEffect(() => {
    latest.current = keys;
  });
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return;
      const target = event.target instanceof Element ? event.target : null;
      const inside = target !== null && (root.current?.contains(target) ?? false);
      if (!inside && target?.closest(OVER)) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        latest.current.onEscape();
      } else if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && inside) {
        event.preventDefault();
        latest.current.onSubmit();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [root]);
}
