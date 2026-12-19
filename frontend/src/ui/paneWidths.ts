/**
 * @file paneWidths.ts
 * @description The desktop's resizable columns: the section pane (one width for every section), the mail list and the side panel (the calendar's event sheet among them). Each keeps the width the person dragged it to on this device (settingsStore `paneWidths`, a layout rather than a preference that follows the person), within its bounds; until then the layout's own default stays in charge. `usePaneResize` is what Frameer's PaneSeparator (and AppFrame's `paneResize`, SidePanel's `resize`) needs; `useDrawnWidth` follows a column whose default changes with the window, so a first drag starts from what is on screen.
 * Used by: AppShell (the pane and the side panel), StageBar (the panel's half of the bar), MailPage and listColumn (the mail list), the calendar's panelSide.
 */
import { useEffect, useState, type RefObject } from 'react';
import type { PaneResize } from '@frameer/shell/parts';
import { useSettingsStore, type PaneKey } from '@/stores/settingsStore';

/** The narrowest and widest each column may be dragged: the pane's rows stay readable, the list keeps a subject's worth of words and the reading pane a line of text, the panel its form. */
export const PANE_LIMITS: Readonly<Record<PaneKey, { min: number; max: number }>> = {
  pane: { min: 200, max: 360 },
  mailList: { min: 320, max: 640 },
  panel: { min: 300, max: 640 },
};

/** The width the person gave the column on this device, or null while it has its default. */
export function usePaneWidth(key: PaneKey): number | null {
  return useSettingsStore((s) => s.paneWidths[key] ?? null);
}

/** The column's bounds and what its divider does: keep a new width, or forget it (back to the default). */
export function usePaneResize(key: PaneKey, label: string): PaneResize {
  return {
    label,
    ...PANE_LIMITS[key],
    onChange: (width) => useSettingsStore.getState().setPaneWidth(key, width),
    onReset: () => useSettingsStore.getState().setPaneWidth(key, null),
  };
}

/** A column's drawn width, followed as it changes (a column whose default follows the window). */
export function useDrawnWidth(ref: RefObject<HTMLElement | null>): number | null {
  const [width, setWidth] = useState<number | null>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const seen = new ResizeObserver(() => setWidth(Math.round(el.getBoundingClientRect().width)));
    seen.observe(el);
    return () => seen.disconnect();
  }, [ref]);
  return width;
}
