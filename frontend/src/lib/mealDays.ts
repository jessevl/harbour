/**
 * @file mealDays.ts
 * @description The days a recipe from mail can go to ("Add to meals"): today and the six after it, each with the dinner already planned on it (a dish, "anyone" or "no cooking"), so the picker offers the free evenings and shows what the others hold. Pure.
 * Used by: the recipe card in mail.
 */
import type { Meal } from '@/api/davTypes';
import { addDays } from '@/lib/calendarDates';

export interface MealDay {
  date: string;
  /** What is planned that evening ("" when nothing): the dish, "Anyone", or "No cooking". */
  planned: string;
  meal: Meal | null;
}

/** `count` days from `today`, with what each holds. */
export function mealDays(today: string, meals: readonly Meal[], count = 7): MealDay[] {
  return Array.from({ length: count }, (_, i) => {
    const date = addDays(today, i);
    const meal = meals.find((m) => m.date === date) ?? null;
    const planned = !meal ? '' : meal.dish || (meal.noCooking ? 'No cooking' : meal.anyone ? 'Anyone' : '');
    return { date, planned, meal };
  });
}

/** The first free evening, or today when every evening holds a dinner. */
export function firstFreeDay(days: readonly MealDay[], today: string): string {
  return days.find((d) => d.planned === '')?.date ?? today;
}
