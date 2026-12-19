/**
 * @file popupOpen.ts
 * @description Whether something inside a composer is open that an Escape belongs to first: a menu or panel whose button says `aria-haspopup` and `aria-expanded` (colour and size, Send later, saved replies, free times, the remind menu), or a floating picker. React's key handlers run before the popups' own document listeners close them, so the composer asks before it folds or minimises, and the popup gets this Escape; the next one reaches the composer.
 * Used by: the compose window and the inline reply.
 */
export function popupOpen(root: Element | null): boolean {
  if (document.querySelector('[data-floating-panel]')) return true;
  return root !== null && root.querySelector('[aria-haspopup][aria-expanded="true"]') !== null;
}
