/**
 * @file buttons.ts
 * @description The two button looks of the connector screens: the coral action (Connect, Save, Reconnect) and the quiet outline (Check now, Cancel, Copy code). Plain class strings, so every connect card and panel looks the same.
 * Used by: the connect cards and the connector pages of Settings.
 */
export const PRIMARY_BUTTON = 'inline-flex h-9 max-sm:h-11 items-center justify-center gap-2 self-start rounded-full bg-[var(--coral-strong)] px-4 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
export const QUIET_BUTTON = 'inline-flex h-9 max-sm:h-11 items-center justify-center gap-2 rounded-full border border-[var(--line-2)] px-3.5 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
