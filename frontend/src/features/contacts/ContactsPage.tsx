/**
 * @file ContactsPage.tsx
 * @description Contacts on the stage (`/contacts`): the list of the open folder (All, Homes, People) beside the open card, with search, sort and the coral New contact button in the docked bar and the folder with its counts in the crumb and the status line. On a phone this is the People tab: a search box above the list (New contact is the tab bar's create button), and a card opens over it with a back button. Everything is read from the device's copy of the books.
 * Used by: the `/contacts` route, as a lazy chunk.
 */
import { useCallback, useMemo } from 'react';
import { useRouter } from '@tanstack/react-router';
import { ChromeIcon, Select } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { nowIn } from '@/lib/calendarDates';
import { SORT_LABELS, type SortOrder } from '@/lib/contactsSelect';
import { STAGE_SCROLL, StageCrumb, stageScroll, type StageTool, useStageCreate, useStageTools } from '@frameer/shell/parts';
import { useContactsStore } from '@/stores/contactsStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { CardDetail } from './CardDetail';
import { ContactList } from './ContactList';
import { useContactsView } from './useContactsView';

const NEW = 'inline-flex h-9 max-md:h-11 items-center gap-[7px] rounded-full bg-[var(--coral-strong)] px-3.5 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** The search box follows the store, so choosing a folder (which ends a search) empties it too. */
function SearchBox({ className = '' }: { className?: string }) {
  const query = useContactsStore((s) => s.query);
  return (
    <label className={`relative flex h-9 max-md:h-11 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] pl-3 pr-3 ${className}`}>
      <LineIcon name="search" size={16} className="text-[var(--ink-2)]" />
      <input
        type="search"
        aria-label="Search contacts"
        placeholder="Search people and homes"
        value={query}
        onChange={(event) => useContactsStore.getState().setQuery(event.target.value)}
        className="ml-2 min-w-0 flex-1 bg-transparent text-[13px] max-md:h-11 max-md:text-base text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]"
      />
    </label>
  );
}

function SortSelect() {
  const sort = useContactsStore((s) => s.sort);
  return (
    <span className="inline-flex items-center gap-1.5 text-[var(--ink)]">
      <LineIcon name="sort" size={18} />
      <Select aria-label="Sort" size="sm" value={sort} onChange={(value) => useContactsStore.getState().setSort(value as SortOrder)} options={(Object.keys(SORT_LABELS) as SortOrder[]).map((id) => ({ value: id, label: SORT_LABELS[id] }))} />
    </span>
  );
}

function useContactTools(onNew: () => void): StageTool[] {
  return useMemo(
    () => [
      { id: 'contacts-search', label: 'Search', line: 'search', onClick: () => undefined, node: <SearchBox className="mr-2 w-60 max-lg:w-40" /> },
      { id: 'contacts-sort', label: 'Sort', line: 'sort', onClick: () => undefined, node: <span className="mr-2"><SortSelect /></span> },
      {
        id: 'contacts-new',
        label: 'New contact',
        line: 'new',
        onClick: () => undefined,
        node: (
          <button type="button" onClick={onNew} className={`${NEW} mr-1`}>
            <ChromeIcon name="plus" size={18} />
            New contact
          </button>
        ),
      },
    ],
    [onNew],
  );
}

export function ContactsPage() {
  const isMobile = useIsMobile();
  const router = useRouter();
  const household = useHouseholdStore((s) => s.household);
  const { loaded, failed, cards, books, filter, selectedId } = useContactsStore();
  const store = useContactsStore.getState();
  const v = useContactsView(!isMobile);
  const people = household?.people ?? [];
  const today = nowIn(household?.timeZone ?? 'Europe/Amsterdam').date;
  const onNew = useCallback(() => router.history.push('/contacts/new'), [router]);
  const tools = useContactTools(onNew);
  useStageTools(isMobile ? null : tools);
  // On a phone New contact is the tab bar's create button.
  useStageCreate(isMobile ? { label: 'New contact', run: onNew } : null);

  const list = (
    <ContactList cards={v.shown} listed={v.listed} allCards={cards} people={people} filter={filter} selectedId={v.selected?.id ?? null} onFilter={store.setFilter} onOpen={store.select} books={books} onGone={(id) => v.selected?.id === id && store.select(null)} title={v.title} loaded={loaded} failed={failed} onRetry={store.retry} searching={v.searching} />
  );
  const detail = v.selected ? (
    <CardDetail key={v.selected.id} card={v.selected} allCards={cards} books={books} people={people} today={today} readOnly={books.find((b) => b.id === v.selected?.book)?.readOnly === true} onOpen={store.select} onGone={() => store.select(null)} />
  ) : (
    <p className="px-9 py-10 text-sm text-[var(--ink-2)]">{loaded ? 'Choose a home or a person to see their card.' : failed ? 'The address book could not be loaded.' : 'Loading the address book…'}</p>
  );

  if (isMobile) {
    return (
      <div className="flex h-full min-h-0 flex-col" data-testid="contacts">
        <div {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
          {selectedId && v.selected ? (
            <>
              <button type="button" onClick={() => store.select(null)} className="mx-3 mt-3 inline-flex h-9 max-md:h-11 items-center gap-1 rounded-full px-2 text-[13px] font-medium text-[var(--ink-2)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                <ChromeIcon name="chevronLeft" className="h-4 w-4" />
                {v.title}
              </button>
              {detail}
            </>
          ) : (
            <>
              <div className="px-4 pt-3">
                <SearchBox />
              </div>
              {list}
            </>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="contacts">
      <StageCrumb label={`${v.title} · ${v.counts.people} people · ${v.counts.homes} homes`} />
      <div className="flex min-h-0 flex-1">
        <div {...stageScroll} className={`w-[380px] flex-none overflow-y-auto border-r border-[var(--line)] ${STAGE_SCROLL}`}>
          {list}
        </div>
        <div {...stageScroll} className={`min-w-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
          {detail}
        </div>
      </div>
      <p className="flex gap-2 px-5 py-2.5 text-xs text-[var(--ink-2)]" data-testid="contacts-status">
        <span>{v.counts.people} people</span>·<span>{v.counts.homes} homes</span>·<span>{v.shared}</span>
      </p>
    </div>
  );
}
