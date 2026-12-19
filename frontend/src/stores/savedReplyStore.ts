/**
 * @file savedReplyStore.ts
 * @description Saved replies: the person's own and the Home mailbox's shared ones (any adult edits those), read from the server when compose's menu or the Saved replies page first wants them, and made, changed and deleted from that page. Each change resolves with what went wrong in words (api/requestError, the form's sentence for a refused field), or '' when it was done.
 * Used by: features/mail/SavedRepliesMenu (compose's toolbar) and features/mail/SavedRepliesPage.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { createSavedReply, deleteSavedReply, listSavedReplies, updateSavedReply, type SavedReply, type SavedReplyInput } from '@/api/mailSavedApi';
import { requestErrorMessage } from '@/api/requestError';

interface SavedReplyState {
  replies: SavedReply[];
  loaded: boolean;
  failed: boolean;
  /** Reads the replies (again when `force`). */
  load: (force?: boolean) => Promise<void>;
  create: (input: Required<Pick<SavedReplyInput, 'name' | 'body'>> & { shared: boolean }) => Promise<string>;
  update: (id: string, input: SavedReplyInput) => Promise<string>;
  remove: (id: string) => Promise<string>;
}

/** The form's sentence for each field the server may refuse (never the server's own text). */
const FIELDS = {
  name: 'Give the reply a name of up to 100 letters.',
  body: 'Write the reply, in up to 20,000 letters.',
  shared: 'That list has 200 saved replies; delete one first.',
};

/** The words for a change that failed. */
const failure = (error: unknown): string => requestErrorMessage(error, 'The saved reply could not be saved', { fields: FIELDS });

/** Own replies first, then the shared ones, each by name. */
const sorted = (replies: SavedReply[]): SavedReply[] => [...replies].sort((a, b) => Number(a.shared) - Number(b.shared) || a.name.localeCompare(b.name));

export const useSavedReplyStore = create<SavedReplyState>()(
  devtools(
    (set, get) => ({
      replies: [],
      loaded: false,
      failed: false,
      load: async (force = false) => {
        if (get().loaded && !force) return;
        try {
          set({ replies: sorted(await listSavedReplies()), loaded: true, failed: false }, false, 'loaded');
        } catch {
          set({ loaded: true, failed: true }, false, 'load/failed');
        }
      },
      create: async (input) => {
        try {
          const made = await createSavedReply(input);
          set((s) => ({ replies: sorted([...s.replies, made]) }), false, 'created');
          return '';
        } catch (error) {
          return failure(error);
        }
      },
      update: async (id, input) => {
        try {
          const saved = await updateSavedReply(id, input);
          set((s) => ({ replies: sorted(s.replies.map((r) => (r.id === id ? saved : r))) }), false, 'updated');
          return '';
        } catch (error) {
          return failure(error);
        }
      },
      remove: async (id) => {
        try {
          await deleteSavedReply(id);
          set((s) => ({ replies: s.replies.filter((r) => r.id !== id) }), false, 'removed');
          return '';
        } catch (error) {
          return failure(error);
        }
      },
    }),
    { name: 'savedReplyStore' },
  ),
);
