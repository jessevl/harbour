/**
 * @file halfDays.ts
 * @description The half-day grid of Add care as pure functions: what the plan already holds for the child (a cell is taken by other care, chosen, or free), toggling a half, moving between cells with the arrow keys (taken cells are not stops), and the count under the grid ("2 half days · 7 hours a week").
 * Used by: the half-day grid and Add care.
 */
import type { CareKindId } from '@/generated/careKinds';
import type { CarePlan, Half } from '@/api/careTypes';

/** Monday to Friday, as the plan's cells are numbered 1 to 5. */
export const GRID_WEEKDAYS = [1, 2, 3, 4, 5] as const;
export const GRID_HALVES: readonly Half[] = ['am', 'pm'];

export interface Pick {
  weekday: number;
  half: Half;
}

export type CellState = 'taken' | 'on' | 'free';

/** The kind of care that already holds each half of the week, or null where it is free: `[weekday - 1][half]`. */
export type Taken = { am: CareKindId | null; pm: CareKindId | null }[];

const EMPTY: Taken = GRID_WEEKDAYS.map(() => ({ am: null, pm: null }));

/** The child's halves in the plan's usual week (a cell is `{am, pm}`, `{full}` or a single half). */
export function takenFromPlan(plan: CarePlan | null, child: string, weeks: 'A' | 'B' = 'A'): Taken {
  const cells = plan?.usual[weeks][child];
  if (!cells) return EMPTY;
  return GRID_WEEKDAYS.map((_, i) => {
    const cell: Partial<Record<'am' | 'pm' | 'full', CareKindId>> | undefined = cells[i];
    if (!cell) return { am: null, pm: null };
    return { am: cell.full ?? cell.am ?? null, pm: cell.full ?? cell.pm ?? null };
  });
}

export function isOn(picks: readonly Pick[], weekday: number, half: Half): boolean {
  return picks.some((p) => p.weekday === weekday && p.half === half);
}

export function cellState(taken: Taken, picks: readonly Pick[], weekday: number, half: Half): CellState {
  if (taken[weekday - 1]?.[half]) return 'taken';
  return isOn(picks, weekday, half) ? 'on' : 'free';
}

/** Chooses or un-chooses a half; a taken half cannot be chosen. */
export function toggle(taken: Taken, picks: readonly Pick[], weekday: number, half: Half): Pick[] {
  if (cellState(taken, picks, weekday, half) === 'taken') return [...picks];
  if (isOn(picks, weekday, half)) return picks.filter((p) => !(p.weekday === weekday && p.half === half));
  return [...picks, { weekday, half }].sort((a, b) => a.weekday - b.weekday || (a.half === 'am' ? -1 : 1));
}

/** The weekdays that have a chosen half. */
export function pickedWeekdays(picks: readonly Pick[]): number[] {
  return [...new Set(picks.map((p) => p.weekday))].sort((a, b) => a - b);
}

export type ArrowKey = 'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown';

/** The cell an arrow key moves to from `at`, skipping taken cells and stopping at the grid's edge (no wrapping). */
export function nextCell(taken: Taken, at: Pick, key: ArrowKey): Pick {
  const step = key === 'ArrowLeft' ? { dw: -1, dh: 0 } : key === 'ArrowRight' ? { dw: 1, dh: 0 } : key === 'ArrowUp' ? { dw: 0, dh: -1 } : { dw: 0, dh: 1 };
  let weekday = at.weekday;
  let row = GRID_HALVES.indexOf(at.half);
  for (;;) {
    weekday += step.dw;
    row += step.dh;
    const half = GRID_HALVES[row];
    if (weekday < 1 || weekday > 5 || half === undefined) return at;
    if (!taken[weekday - 1]?.[half]) return { weekday, half };
  }
}

/** "2 half days · 7 hours a week" from the preview's numbers. */
export function halvesSummary(halves: number, minutes: number): string {
  if (halves === 0) return 'No half days chosen';
  const hours = minutes / 60;
  const shown = Number.isInteger(hours) ? String(hours) : hours.toFixed(1);
  return `${halves} half ${halves === 1 ? 'day' : 'days'} · ${shown} ${shown === '1' ? 'hour' : 'hours'} a week`;
}
