/**
 * @file home.tsx
 * @description The `/home` route: the family home page, a page of its own on any laptop at home. The root layout shows it without the shell. `?date=2026-11-09` shows another day.
 */
import { createFileRoute } from '@tanstack/react-router';
import { HomePage } from '@/features/home/HomePage';
import { dateSearch } from '@/lib/dateSearch';

export const Route = createFileRoute('/home')({
  validateSearch: dateSearch,
  component: function Home() {
    const { date } = Route.useSearch();
    return <HomePage date={date ?? ''} />;
  },
});
