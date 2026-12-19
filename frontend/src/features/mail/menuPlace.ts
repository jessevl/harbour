/**
 * @file menuPlace.ts
 * @description Where a Dropdown menu goes on the body: under its button (the docked bar) or above it (the selection pill at the foot of the stage), right-aligned with it, and never taller than the room on that side (it scrolls inside). A function of its own so the menu components export only components.
 * Used by: MailBar's Dropdown (the bar's menus and the selection pill's Move).
 */
import type { CSSProperties } from 'react';

/** The fixed position and the most height of a menu for a button at `rect` in a window of `view`. */
export function menuPlace(rect: Pick<DOMRect, 'top' | 'bottom' | 'right'>, up: boolean, view: { width: number; height: number }): CSSProperties {
  const right = Math.max(8, view.width - rect.right);
  return up ? { bottom: view.height - rect.top + 4, right, maxHeight: Math.max(120, rect.top - 12) } : { top: rect.bottom + 4, right, maxHeight: Math.max(120, view.height - rect.bottom - 12) };
}
