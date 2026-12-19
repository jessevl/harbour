/**
 * @file clearDinner.ts
 * @description Clear dinner, the same from the editor and from the dinner's menu: the delete goes through the sync queue (it shows at once, offline too) and a toast says which dinner went, with Undo, which plans the same dinner again on its day (a new record with the same dish, cook, verb and choices). Clearing can be undone, so it never asks first.
 * Used by: MealEditor and DinnerCell.
 */
import { toastSuccess } from '@frameer/components';
import type { MealInput } from '@/api/calendarApi';
import type { Meal } from '@/api/davTypes';
import { dayLabel } from '@/lib/calendarDates';
import { queueMeal, queueMealDelete } from '@/sync/dav/operations';

/** What a dinner says, without its record id: what Undo plans again. */
export function mealInput(meal: Meal): MealInput {
  return { date: meal.date, dish: meal.dish, cook: meal.cook, verb: meal.verb, anyone: meal.anyone, noCooking: meal.noCooking, reason: meal.reason };
}

/** Clears `meal` and offers Undo in a toast. */
export async function clearDinner(meal: Meal): Promise<void> {
  const input = mealInput(meal);
  await queueMealDelete(meal.id);
  toastSuccess(`Dinner on ${dayLabel(meal.date)} cleared`, () => void queueMeal(input));
}
