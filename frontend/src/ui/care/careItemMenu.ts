/**
 * @file careItemMenu.ts
 * @description The right-click menu of a care item in the calendar's Care row or in a lane, as a pure list, every item with a line icon: Open the care day; for an adult Someone is ill… and Swap this day…, then Change the usual week and Remove care… (danger, only when the block came from a rule). A kid's menu is the first item alone; items a person may not use are left out, not disabled.
 * Used by: CareRow (the Care row and the lanes' care line), through useCareBands.
 */
import type { ContextMenuItem } from '@frameer/components';

export interface CareItemMenuContext {
  /** Only adults change the plan. */
  adult: boolean;
  openDay: () => void;
  changeUsualWeek: () => void;
  /** Someone is ill… and Swap this day… open their dialogs where they live (careIntentStore). */
  sick?: () => void;
  swap?: () => void;
  /** Absent when the block has no rule to remove. */
  remove?: (() => void) | undefined;
}

export function careItemMenu({ adult, openDay, changeUsualWeek, sick, swap, remove }: CareItemMenuContext): ContextMenuItem[] {
  const items: ContextMenuItem[] = [{ id: 'care-day', label: 'Open the care day', line: 'calendar', onClick: openDay }];
  if (!adult) return items;
  if (sick) items.push({ id: 'sick', label: 'Someone is ill…', line: 'sick', divider: true, onClick: sick });
  if (swap) items.push({ id: 'swap', label: 'Swap this day…', line: 'swap', onClick: swap });
  items.push({ id: 'usual-week', label: 'Change the usual week', line: 'hours', divider: true, onClick: changeUsualWeek });
  if (remove) items.push({ id: 'remove', label: 'Remove care…', line: 'trash', variant: 'danger', onClick: remove });
  return items;
}
