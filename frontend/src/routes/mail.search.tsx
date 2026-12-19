/**
 * @file mail.search.tsx
 * @description The `/mail/search?q=…&from=…&to=…&has=attachment&after=…&before=…&in=…&is=…&account=…&thread=…` route: search results beside the thread of the open hit.
 */
import { createFileRoute } from '@tanstack/react-router';
import { SearchResults } from '@/features/mail/SearchResults';
import { filtersFromSearch, searchParams, type MailSearchParams } from '@/lib/mailSearchQuery';

interface MailSearch extends MailSearchParams {
  thread?: string;
}

export const Route = createFileRoute('/mail/search')({
  validateSearch: (search: Record<string, unknown>): MailSearch => ({ ...searchParams(typeof search.q === 'string' ? search.q : '', filtersFromSearch(search)), ...(typeof search.thread === 'string' && search.thread ? { thread: search.thread } : {}) }),
  component: function MailSearchRoute() {
    const { thread, ...search } = Route.useSearch();
    return <SearchResults q={search.q} filters={filtersFromSearch({ ...search })} thread={thread ?? ''} />;
  },
});
