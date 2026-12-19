/**
 * @file SaveSearchButton.tsx
 * @description **Save this search** over the search results: pins the search on screen (its words and filters, kept as the text that would be typed for it, and its account) under Pinned in the mail pane, per person on the server; a search pinned already says under which name and offers **Unpin this search**. A failure says so.
 * Used by: SearchResults.
 */
import { useState } from 'react';
import { ChromeIcon, toastError } from '@frameer/components';
import { queryText, type MailFilters } from '@/lib/mailSearchQuery';
import { useSavedSearchStore } from '@/stores/savedSearchStore';

/** Save this search: pins it under Pinned in the mail pane; a pinned one offers Unpin. */
export function SaveSearchButton({ q, filters }: { q: string; filters: MailFilters }) {
  const text = queryText(q, filters);
  const saved = useSavedSearchStore((s) => s.searches.find((x) => x.query === text && x.account === filters.account));
  const [busy, setBusy] = useState(false);
  if (!text) return null;
  const act = async () => {
    setBusy(true);
    const store = useSavedSearchStore.getState();
    const ok = saved ? await store.remove(saved.id) : (await store.save(text, filters.account)) !== null;
    setBusy(false);
    if (!ok) toastError(saved ? 'That search could not be unpinned. Try again in a moment.' : 'That search could not be saved. Try again in a moment.');
  };
  return (
    <div className="flex items-center gap-2">
      <button type="button" disabled={busy} onClick={() => void act()} className="inline-flex h-[30px] items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50 max-md:h-11">
        <ChromeIcon name="pin" size={13} />
        {saved ? 'Unpin this search' : 'Save this search'}
      </button>
      {saved ? (
        <span role="status" className="text-[12.5px] text-[var(--ink-2)]">
          Pinned in the mail pane as “{saved.name}”.
        </span>
      ) : null}
    </div>
  );
}
