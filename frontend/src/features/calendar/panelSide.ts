/**
 * @file panelSide.ts
 * @description Which side of the window the calendar's floating panel sits on, so it never covers the event being edited: on the right unless the event reaches under it, then on the left. The panel's width is the person's once they resize it (ui/paneWidths). The week keeps its width and its labels, the panel is a sheet over it (shadow, both themes; index.css).
 * Used by: CalendarPage (usePanelSide).
 */
import { useLayoutEffect } from 'react';
import { useSettingsStore } from '@/stores/settingsStore';

export type PanelSide = 'right' | 'left';

export interface Span {
  left: number;
  right: number;
}

/** Room kept between the sheet and what it must not cover. */
const GAP = 8;

/** The panel stays on the right unless the event reaches under it and the left sheet would leave the event clear; an event too wide for either (a day view's block) keeps the right, where its title at the left stays visible. */
export function panelSide(event: Span | null, right: Span, left: Span): PanelSide {
  if (!event) return 'right';
  if (event.right <= right.left - GAP) return 'right';
  if (event.left >= left.right + GAP) return 'left';
  return 'right';
}

/** The panel's gutter on each side and its default width, from the window (the same numbers index.css lays the sheet out with). */
export const PANEL_GUTTER = 12;
export const PANEL_WIDTH_PX = 340;

/** `stageLeft` is where the stage begins (the docked pane's right edge), so a sheet on the left leaves the pane and the rail showing; `width` is the sheet's, which the person may have resized. */
export function sheetSpans(windowWidth: number, stageLeft = 0, width = PANEL_WIDTH_PX): { right: Span; left: Span } {
  const from = stageLeft + PANEL_GUTTER;
  return {
    right: { left: windowWidth - PANEL_GUTTER - width, right: windowWidth - PANEL_GUTTER },
    left: { left: from, right: from + width },
  };
}

/** The sheet's width now: as drawn when it is open, else the width the person gave it, else the default. */
function sheetWidth(): number {
  const drawn = document.querySelector('[data-testid="side-panel"]')?.getBoundingClientRect().width;
  return drawn && drawn > 0 ? drawn : (useSettingsStore.getState().paneWidths.panel ?? PANEL_WIDTH_PX);
}

/** Marks the page with the side (`data-panel-side`), judged on the selected block's place; runs before paint so the sheet never shows on the wrong side first. */
export function usePanelSide(chosen: string, open: boolean): void {
  useLayoutEffect(() => {
    const root = document.documentElement;
    if (!open) {
      delete root.dataset.panelSide;
      root.style.removeProperty('--panel-left');
      return;
    }
    // An event over midnight is drawn in each day it covers (all marked selected): the sheet keeps clear of every part.
    const boxes = [...document.querySelectorAll('[data-testid="event-block"][data-selected]')].map((block) => block.getBoundingClientRect());
    const box = boxes.length > 0 ? { left: Math.min(...boxes.map((b) => b.left)), right: Math.max(...boxes.map((b) => b.right)) } : null;
    const stageLeft = document.querySelector('[data-testid="pane"]')?.getBoundingClientRect().right ?? 0;
    // Judged when the event is chosen: dragging the sheet wider afterwards does not send it to the other side.
    const spans = sheetSpans(window.innerWidth, stageLeft, sheetWidth());
    root.style.setProperty('--panel-left', `${spans.left.left}px`);
    root.dataset.panelSide = panelSide(box, spans.right, spans.left);
    return () => {
      delete root.dataset.panelSide;
      root.style.removeProperty('--panel-left');
    };
  }, [chosen, open]);
}
