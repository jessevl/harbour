/**
 * @file undoLast.ts
 * @description Undo from the keyboard: the newest toast that offers Undo (an archive, a move, Trash or Spam, a snooze, a mute, Block sender, a reminder) is undone exactly as its Undo button would, and the toast goes; when none shows, the Undo of a toast that a later one replaced (kept a minute). Sent and Discarded toasts have their own Undo (undoToastStore) and are not taken by a key.
 * Used by: the mail and calendar pages (`z` and Ctrl/Cmd+Z).
 */
import { useToastStore } from '@frameer/components';
import { takeRetainedUndo } from './toastPolicy';

/** Undoes the newest toast with an Undo; false when there is none. */
export function undoLast(): boolean {
  const { toasts, removeToast } = useToastStore.getState();
  const toast = [...toasts].reverse().find((t) => t.onUndo);
  if (!toast?.onUndo) {
    // A toast that a later one replaced: its action can still be taken back, newest first.
    const retained = takeRetainedUndo();
    if (!retained) return false;
    retained();
    return true;
  }
  removeToast(toast.id);
  toast.onUndo();
  return true;
}
