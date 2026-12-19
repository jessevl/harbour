/**
 * @file SearchHits.tsx
 * @description The hits of a mail search (the matched words marked in subject and snippet) as a list the keyboard drives: ArrowDown from the search field goes to the first hit, j and ArrowDown / k and ArrowUp move between hits, Enter (or a click) opens the hit beside the list, and Escape goes back to the field. Opening a hit keeps the focus on it, so the next j goes on from there.
 * Used by: SearchResults.
 */
import { useRef, type KeyboardEvent } from 'react';
import { ChromeIcon } from '@frameer/components';
import type { SearchHit } from '@/api/mailTypes';
import { rowTime, subjectOf } from '@/lib/mailSelect';
import { aroundFirstMatch, markRuns, searchWords } from '@/lib/markWords';

/** The words of the search lit in a hit's text: a real <mark>, so a screen reader can find them, coloured by a token. */
function Marked({ text, words }: { text: string; words: readonly string[] }) {
  return (
    <>
      {markRuns(text, words).map((run, i) =>
        run.marked ? (
          <mark key={i} className="rounded-[3px] bg-[var(--active)] px-px font-semibold text-[var(--ink)]">
            {run.text}
          </mark>
        ) : (
          run.text
        ),
      )}
    </>
  );
}

export function SearchHits({ hits, thread, today, q = '', onOpen }: { hits: readonly SearchHit[]; thread: string; today: string; q?: string; onOpen: (hit: SearchHit) => void }) {
  const words = searchWords(q);
  const list = useRef<HTMLUListElement>(null);
  const move = (event: KeyboardEvent<HTMLUListElement>) => {
    const buttons = [...(list.current?.querySelectorAll<HTMLButtonElement>('[data-testid="search-hit"]') ?? [])];
    const at = buttons.findIndex((b) => b === document.activeElement);
    if (event.key === 'Escape') {
      event.preventDefault();
      list.current?.closest('section')?.querySelector<HTMLInputElement>('input[type="search"]')?.focus();
      return;
    }
    const step = event.key === 'j' || event.key === 'ArrowDown' ? 1 : event.key === 'k' || event.key === 'ArrowUp' ? -1 : 0;
    if (step === 0 || event.ctrlKey || event.metaKey || event.altKey) return;
    event.preventDefault();
    if (at === -1) return;
    const next = buttons[Math.min(buttons.length - 1, Math.max(0, at + step))];
    next?.focus();
    next?.scrollIntoView?.({ block: 'nearest' });
  };
  return (
    <ul ref={list} onKeyDown={move} className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
      {hits.map((hit) => (
        <li key={hit.message} className="border-b border-[var(--line)] last:border-b-0">
          <button
            type="button"
            data-testid="search-hit"
            aria-current={hit.thread === thread ? 'true' : undefined}
            onClick={() => onOpen(hit)}
            className={`flex w-full flex-col gap-0.5 px-3.5 py-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)] ${hit.thread === thread ? 'bg-[var(--coral-soft)]' : 'hover:bg-[var(--hover)]'}`}
          >
            <span className="flex items-center gap-2">
              <span className="truncate text-sm font-medium text-[var(--ink)]">{hit.from.name || hit.from.address}</span>
              {hit.hasAttachments ? <span role="img" aria-label="Has an attachment" title="Has an attachment" data-testid="hit-attach" className="ml-auto flex-shrink-0 text-[var(--ink-2)]"><ChromeIcon name="paperclip" size={13} aria-hidden="true" /></span> : null}
              <span className={`${hit.hasAttachments ? '' : 'ml-auto '}flex-shrink-0 text-xs tabular-nums text-[var(--ink-2)]`}>{rowTime(hit.date, today)}</span>
            </span>
            <span className="truncate text-[13.5px] text-[var(--ink)]"><Marked text={subjectOf(hit.subject)} words={words} /></span>
            <span className="truncate text-[13px] text-[var(--ink-2)]"><Marked text={aroundFirstMatch(hit.snippet, words)} words={words} /></span>
          </button>
        </li>
      ))}
    </ul>
  );
}
