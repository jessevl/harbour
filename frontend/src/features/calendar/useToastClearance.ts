/**
 * @file useToastClearance.ts
 * @description Keeps the toasts above the grid's foot: the Family band is pinned under the hours (with the status line below it), and a toast at the window's edge covered its dinners and the status text. While the grid is on screen the toast offset (`--toast-offset`, index.css) is the distance from the window's bottom to the top of the band plus a small gap, and it goes back to the stylesheet's own value when the grid leaves.
 * Used by: the time grid.
 */
import { useLayoutEffect, type RefObject } from 'react';

const GAP_PX = 8;

export function useToastClearance(band: RefObject<HTMLElement | null>, active: boolean): void {
  useLayoutEffect(() => {
    const element = band.current;
    if (!active || !element) return undefined;
    const root = document.documentElement;
    const set = () => {
      const top = element.getBoundingClientRect().top;
      // The band is not on screen (a phone, a short window): leave the stylesheet's value.
      if (top <= 0 || window.innerWidth < 768) root.style.removeProperty('--toast-offset');
      else root.style.setProperty('--toast-offset', `${Math.round(window.innerHeight - top + GAP_PX)}px`);
    };
    set();
    const observer = new ResizeObserver(set);
    observer.observe(element);
    observer.observe(root);
    window.addEventListener('resize', set);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', set);
      root.style.removeProperty('--toast-offset');
    };
  }, [band, active]);
}
