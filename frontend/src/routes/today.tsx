/**
 * @file today.tsx
 * @description `/today`, the phone's old Today tab: Today is gone, and the day with its dinner is the calendar's, so an old link or bookmark leads to the Calendar.
 */
import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/today')({
  beforeLoad: () => {
    throw redirect({ to: '/calendar', replace: true });
  },
});
