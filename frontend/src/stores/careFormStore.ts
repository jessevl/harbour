/**
 * @file careFormStore.ts
 * @description The care form that is open on Settings › Care plan: its kind and what it was opened with (Add care's seed, a place, the away days' people). The calendar's care day opens Swap and sick with the same shapes (`CareForm`), in its own state.
 * Used by: features/care (the plan's form host, and what opens a form), ui/care and the calendar (the form shapes).
 */
import { create } from 'zustand';
import type { CareBlock } from '@/api/careTypes';
import type { Person } from '@/api/types';
import type { CarePlace } from '@/api/careTypes';
import type { CareSeries } from '@/lib/careSeries';

/** What Add care starts with: the child, the place and the first day. All optional. */
export interface AddCareSeed {
  /** Edit this series of the plan instead of adding care. */
  edit?: CareSeries;
  child?: string;
  place?: string;
  start?: string;
}

export type CareForm =
  | { kind: 'add'; seed: AddCareSeed }
  | { kind: 'swap'; block: CareBlock; childName: string; date: string; days: readonly string[]; people: readonly Person[] }
  | { kind: 'sick'; child: string; date: string; people: readonly Person[]; placeNames: ReadonlyMap<string, string> }
  | { kind: 'away'; people: readonly Person[]; chosen: readonly string[]; today: string }
  | { kind: 'place'; place: CarePlace | null; places: readonly CarePlace[]; kids: readonly Person[] };

interface CareFormState {
  form: CareForm | null;
  open: (form: CareForm) => void;
  close: () => void;
}

export const useCareFormStore = create<CareFormState>()((set) => ({
  form: null,
  open: (form) => set({ form }),
  close: () => set({ form: null }),
}));
