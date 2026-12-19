/**
 * @file SearchResults.tsx
 * @description Mail search (`/mail/search?q=…&from=…&to=…&has=attachment&after=…&before=…&in=…&is=…&account=…`): the filters (From, To, In, Has attachment, Unread, Starred, the date range, Account) over the hits of the index, cached bodies and the provider's own search merged by message and newest first, beside the thread of the hit that is open (`&thread=`). **Save this search** pins it under Pinned in the mail pane (kept per person on the server); a search that is pinned already offers Unpin instead. A provider that was slow or failed is said in words; the index answer is shown either way.
 * Used by: the `/mail/search` route, as a lazy chunk.
 */
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ChromeIcon } from '@frameer/components';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { searchMail } from '@/api/mailApi';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import type { SearchAnswer } from '@/api/mailTypes';
import { describeSearch, filterCount, searchParams, type MailFilters } from '@/lib/mailSearchQuery';
import { SaveSearchButton } from './SaveSearchButton';
import { StageCrumb, stageScroll, useStageTools } from '@frameer/shell/parts';
import { MailSearchBox } from './MailSearchBox';
import { SearchFilters } from './SearchFilters';
import { SearchHits } from './SearchHits';
import { focusFirstHit } from '@/lib/searchHits';
import { ThreadPane } from './ThreadPane';
import { ThreadActionBar } from './ThreadActionBar';
import { useMailTools } from './useMailTools';
import { useThreadKeys } from './useThreadKeys';
import { useMoveOn } from './useMoveOn';
import { useMailStore } from '@/stores/mailStore';
import { subjectOf } from '@/lib/mailSelect';
import { useToday } from '@/lib/useToday';
import { QuietEmpty } from '@/ui/QuietEmpty';
import { useListColumn } from './listColumn';

/** The provider's own search starts after this pause in the typing; the index answers on every key. */
const PROVIDER_PAUSE_MS = 300;

const PROVIDER_WORDS = {
  done: '',
  partial: 'Some accounts were slow to search; this may not be everything.',
  failed: 'Your provider’s own search did not answer; these are the mails Harbour already knows.',
};

/** "1 Nov 2026" for a day of the date range. */
function dayWords(iso: string): string {
  const [y, m, d] = iso.split('-').map(Number);
  if (!y || !m || !d) return iso;
  return new Date(Date.UTC(y, m - 1, d)).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
}

export function SearchResults({ q, filters, thread }: { q: string; filters: MailFilters; thread: string }) {
  // One key for the words and the filters: an answer belongs to the search that asked for it.
  const key = JSON.stringify(searchParams(q, filters));
  // `full` is false while only Harbour's own index has answered; the provider's answer joins it, newest first, when it comes.
  const [result, setResult] = useState<{ key: string; answer: SearchAnswer | null; full: boolean }>({ key: '', answer: null, full: false });
  // The hits of the last key stay until the next key's index answer replaces them, so the list does not flash empty while typing.
  const fresh = result.key === key;
  const answer = result.answer;
  const failed = fresh && result.answer === null;
  const accounts = useMailAccountsStore((s) => s.accounts);
  const isMobile = useIsMobile();
  const column = useListColumn();
  const navigate = useNavigate();
  const today = useToday();
  const section = useRef<HTMLElement>(null);
  const count = filterCount(filters);
  const [showFilters, setShowFilters] = useState(false);
  // The hit open beside the results has the bar and the keys of a thread in a box.
  const detail = useMailStore((s) => s.detail);
  const open = thread && detail && detail.thread.id === thread ? detail.thread : null;
  const place = open?.inbox ? 'inbox' : 'folder';
  useStageTools(useMailTools(isMobile ? null : open, place));
  useThreadKeys(open);
  // Archived, snoozed or moved from here: back to the results (a phone) or an empty pane.
  useMoveOn(thread || null, false, () => void navigate({ to: '/mail/search', search: searchParams(q, filters) }));

  useEffect(() => {
    const stale = new AbortController();
    const current = () => !stale.signal.aborted;
    // The index answers at once, on every key; the provider's own search, which can take seconds, waits for a pause in the typing and replaces it when it has answered.
    searchMail(q, filters, { index: true, signal: stale.signal }).then(
      (found) => current() && setResult((now) => (now.key === key && now.full ? now : { key, answer: found, full: false })),
      () => undefined,
    );
    const timer = setTimeout(() => {
      searchMail(q, filters, { signal: stale.signal }).then(
        (found) => current() && setResult({ key, answer: found, full: true }),
        () => current() && setResult((now) => (now.key === key && now.answer ? { ...now, full: true } : { key, answer: null, full: true })),
      );
    }, PROVIDER_PAUSE_MS);
    return () => {
      clearTimeout(timer);
      stale.abort();
    };
    // The key holds every word and filter; `filters` is a new object on every render of the route.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  const described = describeSearch(q, filters, dayWords);
  const waiting = !fresh && !answer;
  const providerPending = fresh && !result.full;

  const list = (
    <section ref={section} aria-label="Search results" {...stageScroll} className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto px-4 pb-24 max-sm:px-3">
      <div className={isMobile ? 'pt-1' : 'pt-[calc(var(--stage-top)+12px)]'}>
        <MailSearchBox initial={q} filters={filters} onDown={() => focusFirstHit(section.current)} />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          aria-expanded={showFilters}
          onClick={() => setShowFilters((on) => !on)}
          className="inline-flex h-[30px] items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11"
        >
          <ChromeIcon name="filter" size={13} />
          Filters
          {count > 0 ? (
            <span data-testid="filter-count" aria-label={`${count} on`} className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-[var(--active)] px-1 text-[11px] font-semibold text-[var(--ink)]">
              {count}
            </span>
          ) : null}
        </button>
        <SaveSearchButton q={q} filters={filters} />
      </div>
      {showFilters ? <SearchFilters filters={filters} accounts={accounts} onChange={(next) => void navigate({ to: '/mail/search', search: searchParams(q, next), replace: true })} /> : null}
      {failed ? (
        <p role="status" className="text-sm text-[var(--ink-2)]">
          The search could not run. Try again in a moment.
        </p>
      ) : null}
      {waiting ? (
        <p role="status" className="text-sm text-[var(--ink-2)]">
          Searching for {described}…
        </p>
      ) : null}
      {answer ? (
        <>
          {PROVIDER_WORDS[answer.provider] ? <p className="text-[12.5px] text-[var(--ink-2)]">{PROVIDER_WORDS[answer.provider]}</p> : null}
          {answer.hits.length === 0 && fresh && !providerPending ? (
            <div role="status">
              <QuietEmpty section="mail" size="full" title={`Nothing found for ${described}`}>
                Try fewer words, or search another account.
              </QuietEmpty>
            </div>
          ) : null}
          {answer.hits.length > 0 ? <SearchHits hits={answer.hits} thread={thread} today={today} q={q} onOpen={(hit) => void navigate({ to: '/mail/search', search: { ...searchParams(q, filters), thread: hit.thread } })} /> : null}
          {providerPending ? (
            <p role="status" className="text-[12.5px] text-[var(--ink-2)]">
              Asking your provider too…
            </p>
          ) : null}
        </>
      ) : null}
    </section>
  );

  if (isMobile) {
    return (
      <>
        <StageCrumb label={thread ? subjectOf(open?.subject ?? answer?.hits.find((h) => h.thread === thread)?.subject ?? 'Search') : 'Search'} />
        {thread ? (
          <div className="flex h-full min-h-0 flex-col" data-testid="phone-thread">
            <div className="min-h-0 flex-1">
              <ThreadPane thread={thread} />
            </div>
            {open ? <ThreadActionBar thread={open} href={`/mail/search?${new URLSearchParams({ ...searchParams(q, filters), thread }).toString()}`} place={place} /> : null}
          </div>
        ) : (
          list
        )}
      </>
    );
  }
  return (
    <div className="flex h-full min-h-0">
      <StageCrumb label="Search" />
      <div className={`${column.className} flex-shrink-0 border-r border-[var(--line)]`} style={column.style}>{list}</div>
      <div className="min-w-0 flex-1">{thread ? <ThreadPane thread={thread} /> : <p className="px-10 pt-[calc(var(--stage-top)+28px)] text-sm text-[var(--ink-2)]">Choose a hit to read it here.</p>}</div>
    </div>
  );
}
