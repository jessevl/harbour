/**
 * @file mealMenu.ts
 * @description The right-click menu of a planned dinner, as a pure list, every item with a line icon: Change…, Who cooks (one row of avatars: the adults and Anyone, one choice), No cooking (checkable), Move to another day… and Clear. Only adults plan dinners, so a kid gets no menu, and a day with no dinner has nothing to act on (its Plan dinner button is the way in).
 * Used by: DinnerCell.
 */
import type { ContextMenuItem } from '@frameer/components';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { choiceItem, personOption } from './menuChoices';

export interface MealMenuActions {
  change: () => void;
  /** A person cooks, or `null` for anyone. */
  setCook: (person: Person | null) => void;
  setNoCooking: (on: boolean) => void;
  moveDay: () => void;
  clear: () => void;
}

/** The id of the Anyone option; no person has it. */
const ANYONE = 'anyone';

export function mealMenu(meal: Meal | undefined, people: readonly Person[], canEdit: boolean, actions: MealMenuActions): ContextMenuItem[] {
  if (!canEdit || meal === undefined || !(meal.dish !== '' || meal.anyone || meal.noCooking)) return [];
  const cooks = people.filter((p) => p.role === 'adult');
  return [
    { id: 'change', label: 'Change…', line: 'rename', onClick: actions.change },
    choiceItem(
      'cook',
      'Who cooks',
      'meal',
      {
        kind: 'avatar',
        multiple: false,
        options: [
          ...cooks.map((person) => personOption(person, !meal.noCooking && !meal.anyone && meal.cook === person.id)),
          { id: ANYONE, label: 'Anyone', initials: '', on: !meal.noCooking && meal.anyone },
        ],
        onToggle: (id) => actions.setCook(cooks.find((p) => p.id === id) ?? null),
      },
      true,
    ),
    { id: 'no-cooking', label: 'No cooking', line: 'closed', checked: meal.noCooking, checkbox: true, keepOpen: true, onClick: () => actions.setNoCooking(!meal.noCooking) },
    { id: 'move', label: 'Move to another day…', line: 'calendar', divider: true, onClick: actions.moveDay },
    { id: 'clear', label: 'Clear', line: 'trash', variant: 'danger', divider: true, onClick: actions.clear },
  ];
}
