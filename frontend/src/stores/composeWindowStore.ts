/**
 * @file composeWindowStore.ts
 * @description Where a draft is being written when it is not on the compose page: the one window a new mail opens in (it stays open across the app, can be minimised, expanded to the page and closed) and the one inline reply at the foot of a thread. Only ids and the minimised flag live here; the draft itself is composeStore's. There is one window and one inline reply at a time: a new mail while the window is open brings that window forward instead of making a second (`focusWindow`). An inline reply minimises the open window (it gives the store to the reply and takes its draft back when the reply ends, restored if the reply was what folded it); opening a window ends the inline reply. composeStore holds one open draft, which is why they take turns.
 * Used by: the compose window, the inline reply, the reply and new-mail starters.
 */
import { create } from 'zustand';

export interface InlineReply {
  /** The thread whose foot shows the reply. */
  thread: string;
  draft: string;
}

interface ComposeWindowState {
  /** The draft in the window, or null when there is no window. */
  draft: string | null;
  minimised: boolean;
  inline: InlineReply | null;
  /** The inline reply folded a window that was open: it is restored when the reply ends. */
  foldedByInline: boolean;
  /** Raised to ask the window to take the focus (a new mail while it is open). */
  focusSeq: number;

  /** Opens `draft` in the window (replacing what was there), restored. */
  openWindow: (draft: string) => void;
  /** Brings the open window forward: restored, the inline reply ended, the focus in it. False when there is no window. */
  focusWindow: () => boolean;
  setMinimised: (minimised: boolean) => void;
  /** Closes the window; the draft is kept. */
  closeWindow: () => void;
  /** Starts the inline reply; an open window is minimised, not closed. */
  openInline: (reply: InlineReply) => void;
  closeInline: () => void;
}

export const useComposeWindowStore = create<ComposeWindowState>()((set, get) => ({
  draft: null,
  minimised: false,
  inline: null,
  foldedByInline: false,
  focusSeq: 0,

  openWindow: (draft) => set((s) => ({ draft, minimised: false, inline: null, foldedByInline: false, focusSeq: s.focusSeq + 1 })),
  focusWindow: () => {
    if (!get().draft) return false;
    set((s) => ({ minimised: false, inline: null, foldedByInline: false, focusSeq: s.focusSeq + 1 }));
    return true;
  },
  setMinimised: (minimised) => set((s) => (s.draft ? { minimised, foldedByInline: false } : s)),
  closeWindow: () => set({ draft: null, minimised: false, foldedByInline: false }),
  openInline: (inline) => set((s) => ({ inline, minimised: s.draft ? true : false, foldedByInline: s.draft !== null && (s.foldedByInline || !s.minimised) })),
  closeInline: () => set((s) => ({ inline: null, ...(s.foldedByInline ? { minimised: false } : {}), foldedByInline: false })),
}));
