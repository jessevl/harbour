/**
 * @file careClasses.ts
 * @description The class strings the care screens share: the round and pill buttons, the text field, the coral primary button and the quiet and outlined ones, so the dialogs of the week and the plan look alike and use Frameer tokens only.
 * Used by: the care features and the care parts.
 */
export const FIELD = 'h-10 w-full rounded-[10px] border border-[var(--line-2)] bg-[var(--paper)] px-3 text-sm text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
export const PRIMARY = 'inline-flex h-9 items-center justify-center gap-1.5 rounded-full bg-[var(--coral-strong)] px-4 text-[13px] font-semibold text-[var(--color-button-primary-text)] outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
export const QUIET = 'inline-flex h-9 items-center justify-center gap-1.5 rounded-full px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
export const OUTLINE = 'inline-flex h-9 items-center justify-center gap-1.5 rounded-full border border-[var(--line-2)] px-3.5 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
