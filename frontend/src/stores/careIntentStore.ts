/**
 * @file careIntentStore.ts
 * @description What a care item's menu asked for. The menu sits in the calendar's Care row, far from the dialogs it opens (Someone is ill, Swap this day, Remove care), so it sets an intent and the view that owns the dialog opens it and clears the intent. An intent nobody takes is replaced by the next one.
 * Used by: useCareBands (the menu), the care day panels and the plan's care list.
 */
import { create } from 'zustand';

export type CareIntent =
  /** `block` is the care block's key (`<date>/<child>/<HHMM>`). */
  | { kind: 'sick' | 'swap'; block: string }
  /** `rule` is the id of one of the series' rules. */
  | { kind: 'remove'; rule: string };

interface CareIntentState {
  intent: CareIntent | null;
  ask: (intent: CareIntent) => void;
  clear: () => void;
}

export const useCareIntentStore = create<CareIntentState>((set) => ({
  intent: null,
  ask: (intent) => set({ intent }),
  clear: () => set({ intent: null }),
}));
