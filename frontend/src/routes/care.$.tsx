/**
 * @file care.$.tsx
 * @description The short addresses of care (`/care`, `/care/today`, `/care?day=`): the plan opens Settings › Care plan and a day opens the calendar on that day (movedRedirect).
 */
import { createFileRoute, redirect } from '@tanstack/react-router';
import { movedRedirect, movedSearch } from '@/lib/movedRedirect';

export const Route = createFileRoute('/care/$')({
  validateSearch: movedSearch,
  beforeLoad: ({ params, search }) => {
    throw redirect({ href: movedRedirect(`care/${params._splat ?? ''}`, search), replace: true });
  },
});
