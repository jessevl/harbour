/**
 * @file mailOffline.ts
 * @description What the Mail screens need to know about the device and the connection: which thread was asked for while offline and is not on this device ("Not on this device yet"), and the one word for a write that cannot wait ("Needs a connection": Move to the Home mailbox, Snooze, Compose and Send). The sealed copies themselves are in sync/mail/deviceMail.ts and the queued writes in sync/mail/mailQueue.ts; the mail store only calls into this.
 * Used by: the mail store, the thread pane, the selection pill and the compose store.
 */
import { create } from 'zustand';
import { toastError } from '@frameer/components';

export const MAIL_NEEDS_CONNECTION = 'Needs a connection';

interface MailOfflineState {
  /** The thread that was asked for with no connection and is not on the device. */
  missing: string | null;
  setMissing: (thread: string | null) => void;
}

export const useMailOffline = create<MailOfflineState>()((set) => ({
  missing: null,
  setMissing: (thread) => set({ missing: thread }),
}));

/** True when the browser has no network. */
export function mailOffline(): boolean {
  return typeof navigator !== 'undefined' && navigator.onLine === false;
}

/** For a write that is not queued: says "Needs a connection" and returns true when there is none. */
export function needsConnection(): boolean {
  if (!mailOffline()) return false;
  toastError(MAIL_NEEDS_CONNECTION);
  return true;
}
