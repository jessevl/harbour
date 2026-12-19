/**
 * @file blockKeys.ts
 * @description The keys that move and resize a focused event, as one pure function, so the grid's blocks, the all-day chips, Month's chips and Lanes' chips answer the same keys (Drift moves an item with Alt and the arrows too). Alt and an arrow move it: up and down by the grid's 15 minutes (in Month, by a week), left and right by a day. Alt and Shift with up and down change when a block ends by 15 minutes, with left and right when an all-day event ends by a day.
 * Used by: the block-edit hook and the day-drag hook.
 */
export interface KeyLike {
  key: string;
  altKey: boolean;
  shiftKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
}

/** What a key press asks: `move` or `end` (change the end), by whole `days` and/or `steps` of 15 minutes. */
export interface BlockKeyAction {
  kind: 'move' | 'end';
  days: number;
  steps: number;
}

/** How the keys are read: an hours grid steps in time, Month and Lanes in days (Month's up and down are a week). */
export type KeyAxis = 'time' | 'week' | 'day';

const SIGN: Record<string, number> = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 };

export function blockKeyAction(event: KeyLike, axis: KeyAxis): BlockKeyAction | null {
  if (!event.altKey || event.ctrlKey || event.metaKey) return null;
  const sign = SIGN[event.key];
  if (sign === undefined) return null;
  const vertical = event.key === 'ArrowUp' || event.key === 'ArrowDown';
  if (event.shiftKey) {
    if (axis === 'time') return vertical ? { kind: 'end', days: 0, steps: sign } : null;
    return vertical ? null : { kind: 'end', days: sign, steps: 0 };
  }
  if (!vertical) return { kind: 'move', days: sign, steps: 0 };
  if (axis === 'time') return { kind: 'move', days: 0, steps: sign };
  return axis === 'week' ? { kind: 'move', days: 7 * sign, steps: 0 } : null;
}

/** The words that say these keys, for a block's description (read after its name). */
export function keysHint(axis: KeyAxis): string {
  if (axis === 'time') return 'Alt and the arrow keys move it: up and down by 15 minutes, left and right by a day. Alt, Shift and up or down change when it ends.';
  if (axis === 'week') return 'Alt and the arrow keys move it: left and right by a day, up and down by a week.';
  return 'Alt and left or right move it by a day. Alt, Shift and left or right change its last day.';
}
