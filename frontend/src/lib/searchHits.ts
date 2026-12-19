/**
 * @file searchHits.ts
 * @description Moving the focus from the search field into the hits of a mail search.
 * Used by: SearchResults.
 */

/** Focuses the first hit of the list `section` holds (the search field's ArrowDown). */
export function focusFirstHit(section: HTMLElement | null): void {
  section?.querySelector<HTMLButtonElement>('[data-testid="search-hit"]')?.focus();
}
