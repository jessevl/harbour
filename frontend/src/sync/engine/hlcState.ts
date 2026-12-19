/**
 * @file hlcState.ts
 * @description Persists the hybrid logical clock, so timestamps keep increasing across sessions.
 *
 * Used by: the engine and the operations.
 */
import { getMeta, setMeta } from '../offlineDb';
import { getHLC } from './hlc';

const KEY = 'hlc';

/** Restores the clock from IndexedDB. */
export async function restoreHLCState(): Promise<void> {
  const state = await getMeta<{ ts: number; counter: number }>(KEY);
  if (state) getHLC().restore(state);
}

/** Writes the current clock to IndexedDB. */
export async function persistHLCState(): Promise<void> {
  await setMeta(KEY, getHLC().export());
}
