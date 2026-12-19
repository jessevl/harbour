/**
 * @file remindOpen.ts
 * @description How the More menu opens the reminder menu of the thread's bar: a window event the bar's RemindMenu listens for.
 * Used by: MailBar (the More menu's "Remind me if no reply"), RemindMenu.
 */
export const REMIND_OPEN_EVENT = 'harbour:remind-menu';

/** Opens the reminder menu of a thread's bar. */
export function openRemindMenu(thread: string): void {
  window.dispatchEvent(new CustomEvent(REMIND_OPEN_EVENT, { detail: thread }));
}
