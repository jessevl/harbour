/**
 * @file leaving.ts
 * @description Takes threads off the screen in the press's own frame: the DOM nodes of a leaving thread (its list row, and the pane or sheet that shows it open, on a phone with the header's large title) get `data-leaving`, which the stylesheet hides (index.css). React then does its real work (the list without the row, the page opening the next thread or going back) after that frame is painted. A row's disappearance is one attribute and one style change instead of a render of the list, the unmount of the thread's body and its picture frame, and the layout that follows, which on a phone at a quarter of the speed took 140 to 300 ms.
 * Used by: the mail store (Archive, Snooze, moves) and mailBulk.
 */
import { followPointer } from './rowHover';

export function markLeaving(ids: readonly string[]): void {
  if (typeof document === 'undefined') return;
  let sheet = false;
  for (const id of ids) {
    const quoted = id.replace(/["\\]/g, '\\$&');
    for (const el of document.querySelectorAll(`[data-thread="${quoted}"],[data-open-thread="${quoted}"]`)) {
      el.setAttribute('data-leaving', '');
      if (el.getAttribute('data-testid') === 'phone-thread') sheet = true;
    }
  }
  // The row below is under the mouse now; its buttons show without a move of the mouse, for the next press.
  followPointer();
  if (!sheet) return;
  // On a phone the thread's subject is also the header's large title, and the header is taller than the list's by it: the page's own header follows the path a moment later, so the large title goes now and the list's top padding is set to what the list's header will be, and the list is not seen under a tall empty header for those frames (the page's own measure then agrees with it).
  document.querySelector('[data-testid="large-title"]')?.setAttribute('data-leaving', '');
  document.getElementById('main')?.style.setProperty('--phone-top', 'calc(var(--phone-bar) + 6px)');
}
