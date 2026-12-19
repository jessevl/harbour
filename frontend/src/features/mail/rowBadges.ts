/**
 * @file rowBadges.ts
 * @description The small counts of the mail list, in one look: the ink-filled badge (the page's ink with the paper's ink on it, so light on dark in the light theme and dark on light in the dark theme) that says how many messages a conversation has and how many Updates are new.
 * Used by: ThreadRow (the message count) and UpdatesRow ("3 new").
 */

/** The count badge: a rounded box in the ink, its number in the paper's colour. */
export const COUNT_BADGE = 'inline-flex h-[18px] min-w-[18px] flex-shrink-0 items-center justify-center whitespace-nowrap rounded-md bg-[var(--ink)] px-1 text-[11px] font-semibold tabular-nums text-[var(--paper)]';
