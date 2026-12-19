/**
 * @file keyboardInset.ts
 * @description How much of the layout viewport the phone's on-screen keyboard covers, from `visualViewport`: the layout height minus the visible height minus the visible area's offset from the top. Small differences (a collapsing browser bar) are not a keyboard. The hook follows `resize` and `scroll` of the visual viewport.
 * Why: the compose toolbar has to sit just above the keyboard instead of scrolling away under it.
 * Used by: ComposeToolbar.
 */
import { useEffect, useState } from 'react';

/** Below this many pixels a viewport change is the browser's own bar, not a keyboard. */
export const KEYBOARD_MIN = 120;

/** The covered height at the bottom, or 0 when no keyboard is up. */
export function keyboardInset(layoutHeight: number, visibleHeight: number, offsetTop: number): number {
  const covered = layoutHeight - visibleHeight - offsetTop;
  return covered >= KEYBOARD_MIN ? Math.round(covered) : 0;
}

export function useKeyboardInset(): number {
  const [inset, setInset] = useState(0);
  useEffect(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;
    const update = () => setInset(keyboardInset(window.innerHeight, viewport.height, viewport.offsetTop));
    update();
    viewport.addEventListener('resize', update);
    viewport.addEventListener('scroll', update);
    return () => {
      viewport.removeEventListener('resize', update);
      viewport.removeEventListener('scroll', update);
    };
  }, []);
  return inset;
}
