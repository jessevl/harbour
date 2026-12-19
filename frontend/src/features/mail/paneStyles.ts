/**
 * @file paneStyles.ts
 * @description The classes of the mail sidebar's rows: the tree row, its current state (coral-soft fill, coral ink, hairline ring) and the idle hover, the same strings the section pane uses so a folder row looks like any other row.
 * Used by: MailAccountTree, FolderLink, FolderOps, FolderFind, PinnedFolders.
 */
export const PANE_ROW = 'icon-hv flex h-[var(--tree-row-h)] min-w-0 items-center gap-[9px] rounded-[var(--radius-tree)] px-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
export const PANE_CURRENT = 'bg-[var(--coral-soft)] font-medium text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]';
export const PANE_IDLE = 'text-[var(--ink)] hover:bg-[var(--hover)]';
/** The small round buttons at a row's edge (the fold chevron, the pin). */
export const PANE_TINY = 'flex h-6 w-6 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
