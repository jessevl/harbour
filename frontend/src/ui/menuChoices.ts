/**
 * @file menuChoices.ts
 * @description The compact choice rows of Harbour's context menus as pure data: a person's avatar option (their initial on their hue, their name as its label) and the ready-made rows For (several people), Who does it and Who cooks (one). Frameer draws the row (28 px avatars, a coral ring on the chosen ones, arrow keys inside it); here is only what is in it. Coral is never a person's colour: the hue is always the person's own.
 * Used by: eventMenu, mealMenu.
 */
import type { ContextMenuChoice, ContextMenuItem } from '@frameer/components';
import type { Person } from '@/api/types';

/** One avatar option: the person's name (or `label`) is its accessible name and its tooltip. */
export function personOption(person: Person, on: boolean, label: string = person.name): ContextMenuChoice {
  return { id: person.id, label, hue: person.hue, initials: person.initial, on };
}

/** A menu item that is one row of choices: its own click does nothing, the options call `onToggle`. */
export function choiceItem(id: string, label: string, line: NonNullable<ContextMenuItem['line']>, choices: NonNullable<ContextMenuItem['choices']>, divider = false): ContextMenuItem {
  return { id, label, line, ...(divider ? { divider: true } : {}), onClick: () => undefined, choices };
}
