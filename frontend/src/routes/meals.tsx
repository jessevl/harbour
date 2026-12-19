/**
 * @file meals.tsx
 * @description The `/meals` address: the dinners are on the calendar, so it opens the calendar on the day or week it named (movedRedirect).
 */
import { createFileRoute, redirect } from '@tanstack/react-router';
import { movedRedirect, movedSearch } from '@/lib/movedRedirect';

export const Route = createFileRoute('/meals')({
  validateSearch: movedSearch,
  beforeLoad: ({ search }) => {
    throw redirect({ href: movedRedirect('meals', search), replace: true });
  },
});
