/**
 * @file mailRemindersStore.ts
 * @description "Remind me if nobody replies": the person's waiting reminders (read from `GET /api/mail/reminders`, soonest first), making one on a thread, taking it back, and the one a thread has. A reminder needs a connection (it is kept on the server so it fires with the app closed). When one fires, the Inbox leads with the thread under "No reply yet".
 * Used by: the Remind menu on the thread bar, the Send button's menu (through composeStore) and the Waiting for reply page.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { toastError, toastSuccess } from '@frameer/components';
import { listReminders, setReminder } from '@/api/mailApi';
import type { Reminder } from '@/api/mailTypes';
import { isNetworkError } from '@/sync/engine/utils';
import { MAIL_NEEDS_CONNECTION, needsConnection } from '@/stores/mailOffline';

interface RemindersState {
  reminders: Reminder[];
  loaded: boolean;
  failed: boolean;
  load: () => Promise<void>;
  /** Asks to look for a reply in `thread` at `at`; `words` is how the toast says the time. Resolves true when the server took it. */
  remind: (thread: string, at: string, words: string) => Promise<boolean>;
  /** Takes a reminder back (a thread's, or one of the page's rows). */
  cancel: (thread: string) => Promise<void>;
}

/** The reminder a thread has, if any. */
export const reminderOf = (reminders: readonly Reminder[], thread: string): Reminder | undefined => reminders.find((r) => r.thread.id === thread);

export const useMailReminders = create<RemindersState>()(
  devtools(
    (set, get) => ({
      reminders: [],
      loaded: false,
      failed: false,

      load: async () => {
        try {
          set({ reminders: await listReminders(), loaded: true, failed: false }, false, 'loaded');
        } catch {
          set({ failed: true, loaded: true }, false, 'failed');
        }
      },

      remind: async (thread, at, words) => {
        if (needsConnection()) return false;
        try {
          await setReminder({ thread }, at);
        } catch (error) {
          toastError(isNetworkError(error) ? MAIL_NEEDS_CONNECTION : 'That reminder could not be set.');
          return false;
        }
        toastSuccess(`You will be reminded ${words} if nobody has replied`, () => void get().cancel(thread));
        await get().load();
        return true;
      },

      cancel: async (thread) => {
        if (needsConnection()) return;
        const mine = reminderOf(get().reminders, thread);
        set({ reminders: get().reminders.filter((r) => r.thread.id !== thread) }, false, 'cancelling');
        try {
          await setReminder({ thread }, null);
        } catch {
          if (mine) set({ reminders: [...get().reminders, mine] }, false, 'restore');
          toastError('That reminder could not be cancelled.');
          return;
        }
        await get().load();
      },
    }),
    { name: 'mailReminders', enabled: import.meta.env.DEV },
  ),
);
