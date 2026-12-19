/**
 * @file PinnedSearches.tsx
 * @description The saved searches among Pinned in the mail pane: one row per search, in the order pinned, named as it was saved, a link to `/mail/search` with the search's words and filters (current in coral while it is the search on screen), and an Unpin button that shows on hover and on focus, as a pinned folder's pin does. The searches are the person's, kept on the server (stores/savedSearchStore).
 * Used by: PinnedFolders.
 */
import { useLocation, useNavigate } from '@tanstack/react-router';
import { ChromeIcon, toastError } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { SavedSearch } from '@/api/mailSavedApi';
import { savedSearchParams, searchParams, filtersFromSearch } from '@/lib/mailSearchQuery';
import { useSavedSearchStore } from '@/stores/savedSearchStore';
import { useUIStore } from '@/stores/uiStore';
import { PANE_CURRENT, PANE_IDLE, PANE_ROW, PANE_TINY } from './paneStyles';

/** Whether the search on screen is this saved one (its words and filters, whatever the open thread). */
function isCurrent(saved: SavedSearch, pathname: string, search: Record<string, unknown> | undefined): boolean {
  if (pathname !== '/mail/search' || !search) return false;
  const here = searchParams(typeof search.q === 'string' ? search.q : '', filtersFromSearch(search));
  return JSON.stringify(here) === JSON.stringify(savedSearchParams(saved.query, saved.account));
}

function SearchRow({ saved, current }: { saved: SavedSearch; current: boolean }) {
  const navigate = useNavigate();
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  const params = savedSearchParams(saved.query, saved.account);
  const href = `/mail/search?${new URLSearchParams(Object.entries(params).filter((e): e is [string, string] => typeof e[1] === 'string')).toString()}`;
  return (
    <li className="group relative flex items-center">
      <span aria-hidden="true" className="w-6 flex-shrink-0" />
      <a
        href={href}
        aria-current={current ? 'page' : undefined}
        title={saved.query}
        onClick={(event) => {
          event.preventDefault();
          setDrawerOpen(false);
          void navigate({ to: '/mail/search', search: params });
        }}
        className={`${PANE_ROW} min-w-0 flex-1 ${current ? PANE_CURRENT : PANE_IDLE}`}
      >
        <LineIcon name="search" size={18} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">{saved.name}</span>
      </a>
      <button
        type="button"
        aria-label={`Unpin the search ${saved.name}`}
        onClick={() => void useSavedSearchStore.getState().remove(saved.id).then((ok) => ok || toastError('That search could not be unpinned. Try again in a moment.'))}
        className={`${PANE_TINY} absolute right-1 bg-[var(--paper)] opacity-0 group-hover:opacity-100 focus-visible:opacity-100`}
      >
        <ChromeIcon name="pin" size={13} />
      </button>
    </li>
  );
}

export function PinnedSearches() {
  const searches = useSavedSearchStore((s) => s.searches);
  const { pathname, search } = useLocation();
  return (
    <>
      {searches.map((saved) => (
        <SearchRow key={saved.id} saved={saved} current={isCurrent(saved, pathname, search)} />
      ))}
    </>
  );
}
