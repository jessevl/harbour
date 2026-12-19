/**
 * @file MailSearchBox.tsx
 * @description The search field over the list column: `/` focuses it from anywhere on the mail screens; the results follow the typing (on every key, the same search page with its address replaced; the field keeps its focus and caret across the move) and Enter opens `/mail/search?q=…` at once; the page merges the index, cached bodies and the provider's own search. `from:`, `to:`, `has:attachment`, `after:`, `before:`, `in:`, `is:unread` and `is:starred` typed among the words set the filters (lib/mailSearchQuery); a filter alone, with no words, is a search. The box keeps what was searched while the results are open, and the filters already set stay. On a phone it sits under the Mail tab's large title.
 * Used by: the mail page (the list column, and the phone's Mail tab) and the search results.
 */
import { useLayoutEffect, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useShortcut } from '@/lib/shortcuts';
import { isEmptySearch, mergeFilters, NO_FILTERS, parseSearchInput, queryText, searchParams, type MailFilters } from '@/lib/mailSearchQuery';

/** The last key typed in a search box (the list column's box when the search page opens, the search page's own when the route renders again): the next box starts from its text and takes the focus and the caret at once, so no key is lost between the two. It holds for this long, which is only the time of a route change. */
const CARRY_MS = 1000;
const carry = { text: '', start: 0, end: 0, at: -Infinity };
const carried = () => performance.now() - carry.at < CARRY_MS;

export function MailSearchBox({ initial = '', filters = NO_FILTERS, onDown }: { initial?: string; filters?: MailFilters; /** ArrowDown in the field: into the hits. */ onDown?: () => void }) {
  const [text, setText] = useState(() => (carried() ? carry.text : initial));
  const navigate = useNavigate();
  const field = useRef<HTMLInputElement>(null);
  // The search the page shows already: the live search does not ask for it again.
  const shown = useRef<string | null>(null);
  if (shown.current === null) {
    const { q, ...typed } = parseSearchInput(text);
    shown.current = text === '' ? '' : queryText(q, mergeFilters(filters, typed));
  }
  useShortcut('mail.search', () => field.current?.focus());
  // A box that comes up within the carry time of a key takes the focus and the caret at once (layout effect: before the next key can go to the body).
  useLayoutEffect(() => {
    const input = field.current;
    if (input && carried()) {
      input.focus();
      input.setSelectionRange(carry.start, carry.end);
    }
  }, []);
  const run = (replace: boolean, value = text) => {
    const { q, ...typed } = parseSearchInput(value);
    const next = mergeFilters(filters, typed);
    if (isEmptySearch(q, next) || queryText(q, next) === shown.current) return;
    shown.current = queryText(q, next);
    void navigate({ to: '/mail/search', search: searchParams(q, next), ...(replace ? { replace } : {}) });
  };
  return (
    <form
      role="search"
      onSubmit={(event) => {
        event.preventDefault();
        run(false);
      }}
      className="relative flex h-9 max-md:h-11 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] pl-3 pr-3"
    >
      <LineIcon name="search" size={16} className="text-[var(--ink-2)]" />
      <input
        ref={field}
        type="search"
        aria-label="Search mail"
        placeholder="Search mail"
        value={text}
        onChange={(event) => {
          // The results follow the typing at once (the page asks Harbour's own index on every key and the provider after a pause); the address is replaced so Back leaves the search.
          const input = event.target;
          // Remembered before the move: the next box (the search page's own) starts from it.
          Object.assign(carry, { text: input.value, start: input.selectionStart ?? input.value.length, end: input.selectionEnd ?? input.value.length, at: performance.now() });
          setText(input.value);
          run(window.location.pathname === '/mail/search', input.value);
        }}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' && onDown) {
            event.preventDefault();
            onDown();
          }
        }}
        className="ml-2 min-w-0 flex-1 bg-transparent text-[13px] max-md:h-11 max-md:text-base text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]"
      />
    </form>
  );
}
