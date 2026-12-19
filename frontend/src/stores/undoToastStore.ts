/**
 * @file undoToastStore.ts
 * @description The one Undo toast of compose: "Sent to Wil and Silke", "Scheduled for Monday 07:30" or "Draft discarded", with the moment its Undo ends. It lives apart from the compose store so the shell can show it over every section without loading compose: the toast is mounted in the root layout and reads only this. A newer toast replaces the one before, as there is one Undo at a time.
 * Used by: the compose store (which raises and ends it) and the Undo toast in the shell.
 */
import { create } from 'zustand';

export interface UndoToast {
  id: number;
  /** `sent` (and scheduled) takes the message back from the outbox; `discarded` keeps the draft. */
  kind: 'sent' | 'discarded';
  /** The outbox row a sent toast takes back. */
  outbox: string;
  /** The draft a discarded toast gives back. */
  draft: string;
  text: string;
  /** When Undo ends (ms since the epoch): the toast shows only the time that is left. */
  until: number;
}

interface UndoToastState {
  toast: UndoToast | null;
  /** Raises a toast and returns its id. */
  show: (toast: Omit<UndoToast, 'id'>) => number;
  /** Ends the toast with that id (any toast without one). */
  clear: (id?: number) => void;
}

let next = 0;

export const useUndoToastStore = create<UndoToastState>()((set, get) => ({
  toast: null,
  show: (toast) => {
    next += 1;
    set({ toast: { ...toast, id: next } });
    return next;
  },
  clear: (id) => {
    if (id === undefined || get().toast?.id === id) set({ toast: null });
  },
}));
