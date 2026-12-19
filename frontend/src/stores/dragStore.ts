/**
 * @file dragStore.ts
 * @description The drag in progress: what is carried (a thread, an attachment, a contact, an address, a dinner), the target it hovers and whether dropping there is allowed, with the words the drop hint shows. The browser hides a drag's data until the drop, so hovering targets read the payload from here.
 *
 * It holds one typed payload and a target that carries its own sentence.
 * Used by: lib/dnd (sources, targets and the drop hint).
 */
import { create } from 'zustand';
import type { DragPayload } from '@/lib/dnd/payload';

export interface DragTarget {
  id: string;
  /** What dropping here does ("Move to Receipts"), or why it cannot ("This folder is in another account"). */
  hint: string;
  refused: boolean;
}

interface DragState {
  payload: DragPayload | null;
  target: DragTarget | null;
  start: (payload: DragPayload) => void;
  setTarget: (target: DragTarget | null) => void;
  end: () => void;
}

export const useDragStore = create<DragState>()((set) => ({
  payload: null,
  target: null,
  start: (payload) => set({ payload, target: null }),
  setTarget: (target) => set((s) => (s.target?.id === target?.id && s.target?.hint === target?.hint ? s : { target })),
  end: () => set({ payload: null, target: null }),
}));
