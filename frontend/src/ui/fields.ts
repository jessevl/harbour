/**
 * @file fields.ts
 * @description The classes the calendar's panels share: the small-capitals label (Find a time) and the 36 px text field with 14 px text (44 px and 16 px on a phone) that sits in a property row. The group a label and its field once made is Frameer's `PropertyRow` now.
 * Used by: the event panel, the new event panel and Find a time.
 */

export const LABEL = 'text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

export const FIELD = 'h-9 rounded-[var(--radius-glyph)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 text-sm text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:text-base';
