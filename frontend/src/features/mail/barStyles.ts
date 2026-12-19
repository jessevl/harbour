/**
 * @file barStyles.ts
 * @description The class names that the docked bar's thread buttons (MailBar) and the selection pill's menus (MailSelectionPill) share: the round icon button (pressed toggles are filled) and a row of a dropdown menu.
 * Used by: MailBar and MailSelectionPill.
 */
export const ICON = 'flex h-9 w-9 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-3)] aria-pressed:text-[var(--ink)] aria-pressed:shadow-[inset_0_0_0_1px_var(--line-2)] aria-expanded:bg-[var(--hover)] disabled:opacity-60';
export const ITEM = 'flex h-9 w-full items-center rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
