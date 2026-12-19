/**
 * @file family.$.tsx
 * @description Every path of the Family section that was (`/family/...`) leads where it lives now (movedRedirect): Care's plan to Settings › Care plan, everything else to the calendar. Old links, bookmarks and notifications keep working.
 */
import { createFileRoute, redirect } from '@tanstack/react-router';
import { movedRedirect, movedSearch } from '@/lib/movedRedirect';

export const Route = createFileRoute('/family/$')({
  validateSearch: movedSearch,
  beforeLoad: ({ params, search }) => {
    throw redirect({ href: movedRedirect(`family/${params._splat ?? ''}`, search), replace: true });
  },
});
