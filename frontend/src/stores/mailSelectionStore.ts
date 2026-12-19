/**
 * @file mailSelectionStore.ts
 * @description Which threads of the list are selected: the ids and the anchor of a Shift range (the pure rules are in lib/mailSelection), and whether a phone is in "Select" mode, where a tap on a row selects it instead of opening it. It is cleared when the view changes, when Escape is pressed, and by the actions that end a selection; threads that leave the list are dropped from it.
 * Used by: the mail page, ThreadList, ThreadRow, SelectionBar and the mail drops.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { all, NO_SELECTION, prune, range, toggle, type Selection } from '@/lib/mailSelection';

interface SelectionState extends Selection {
  /** A phone's "Select" mode: taps select. It ends with the last row unselected or Done. */
  selecting: boolean;
  toggle: (id: string) => void;
  /** Adds the rows between the anchor and `to`; `order` is the page's ids as listed. */
  range: (order: readonly string[], to: string) => void;
  selectAll: (order: readonly string[]) => void;
  /** Drops the threads that are no longer in the list. */
  prune: (order: readonly string[]) => void;
  /** Selects exactly these threads (what an action could not do is selected again). */
  only: (ids: readonly string[]) => void;
  startSelecting: (id: string) => void;
  clear: () => void;
}

export const useMailSelectionStore = create<SelectionState>()(
  devtools(
    (set) => ({
      ...NO_SELECTION,
      selecting: false,
      toggle: (id) =>
        set((s) => {
          const next = toggle(s, id);
          return { ...next, selecting: s.selecting && next.ids.length > 0 };
        }, false, 'toggle'),
      range: (order, to) => set((s) => range(s, order, to), false, 'range'),
      selectAll: (order) => set(all(order), false, 'all'),
      prune: (order) =>
        set((s) => {
          const next = prune(s, order);
          return next === s ? s : { ...next, selecting: s.selecting && next.ids.length > 0 };
        }, false, 'prune'),
      only: (ids) => set((s) => ({ ids: [...ids], anchor: ids[ids.length - 1] ?? null, selecting: s.selecting && ids.length > 0 }), false, 'only'),
      startSelecting: (id) => set({ ids: [id], anchor: id, selecting: true }, false, 'start'),
      clear: () => set((s) => (s.ids.length === 0 && !s.selecting ? s : { ...NO_SELECTION, selecting: false }), false, 'clear'),
    }),
    { name: 'mailSelection' },
  ),
);
