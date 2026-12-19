/**
 * @file mealMoveContext.ts
 * @description How "Move to another day…" of a dinner is shown. A page that owns the side panel (Meals, the calendar) provides a function that opens `MoveMealForm` in its own panel stack; without one, DinnerCell shows the form as a dialog (the phone's day list, the family home page).
 * Used by: DinnerCell, MealsView, the calendar page.
 */
import { createContext, useContext } from 'react';
import type { Meal } from '@/api/davTypes';

export type OpenMealMove = (meal: Meal) => void;

export const MealMoveContext = createContext<OpenMealMove | null>(null);

export const useMealMove = (): OpenMealMove | null => useContext(MealMoveContext);
