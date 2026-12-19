/**
 * @file CommandPalette.tsx
 * @description The command palette: Cmd or Ctrl + K opens a search box over the stage that finds mail (the index), events and contacts and offers actions (go to a place, new mail, new event, a Settings page). It is a combobox with a listbox: Up and Down move through the rows (focus stays in the box), Enter opens the row, Escape closes it and puts the focus back where it was, and a status line says how many rows there are. Nothing is asked of the server until the typing pauses. Desktop only; a phone has the search fields of Mail and Calendar. A lazy chunk: AppShell loads it on the first Cmd+K.
 * Used by: AppShell, as a lazy chunk.
 */
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useRouter } from '@tanstack/react-router';
import { NO_FILTERS, searchParams } from '@/lib/mailSearchQuery';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { shortcuts } from '@/lib/shortcuts';
import type { PaletteGroup, PaletteRow, PaletteTarget } from '@/lib/paletteSearch';
import { useContactsStore } from '@/stores/contactsStore';
import { usePaletteSearch } from './usePaletteSearch';

const GROUPS: readonly PaletteGroup[] = ['Actions', 'Mail', 'Events', 'Contacts'];

/** Runs `run` once the calendar page has registered its New event key (it mounts after the route changes), giving up after a second. */
function whenCalendarReady(run: () => void): void {
  const until = Date.now() + 1000;
  const tick = () => {
    if (shortcuts.active().has('calendar.new')) run();
    else if (Date.now() < until) window.setTimeout(tick, 50);
  };
  tick();
}

export function CommandPalette({ onClose }: { onClose: () => void }) {
  const [query, setQuery] = useState('');
  // The row under the cursor is kept by id, so a list that grows while a search answers does not move it.
  const [activeId, setActiveId] = useState('');
  const { rows, searching } = usePaletteSearch(query);
  const router = useRouter();
  const { startNew } = useOpenDraft();
  const input = useRef<HTMLInputElement>(null);
  const id = useId();
  const listId = `${id}-list`;
  const optionId = (row: PaletteRow) => `${id}-${row.id}`;
  const index = Math.max(0, rows.findIndex((r) => r.id === activeId));
  const current: PaletteRow | undefined = rows[index];
  const currentDomId = current ? optionId(current) : '';

  useEffect(() => {
    const before = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    input.current?.focus();
    return () => before?.focus();
  }, []);

  useEffect(() => {
    document.getElementById(currentDomId)?.scrollIntoView?.({ block: 'nearest' });
  }, [currentDomId]);

  const choose = useCallback(
    (target: PaletteTarget) => {
      onClose();
      switch (target.kind) {
        case 'go':
          router.history.push(target.href);
          break;
        case 'thread':
          void router.navigate({ to: '/mail/search', search: { ...searchParams(target.q, NO_FILTERS), thread: target.thread } });
          break;
        case 'contact':
          useContactsStore.getState().select(target.id);
          router.history.push('/contacts');
          break;
        case 'search':
          void router.navigate({ to: '/mail/search', search: searchParams(target.q, NO_FILTERS) });
          break;
        case 'key':
          // After the box has gone and given the focus back, so a menu the key opens keeps it.
          window.setTimeout(() => shortcuts.run(target.id), 60);
          break;
        case 'action':
          if (target.name === 'new-mail') {
            void startNew();
          } else {
            router.history.push('/calendar');
            whenCalendarReady(() => shortcuts.run('calendar.new'));
          }
          break;
      }
    },
    [onClose, router, startNew],
  );

  const move = (step: number) => {
    const next = rows[(index + step + rows.length) % rows.length];
    if (next) setActiveId(next.id);
  };

  const onKeyDown = (event: React.KeyboardEvent) => {
    if (event.key === 'ArrowDown') move(1);
    else if (event.key === 'ArrowUp') move(-1);
    else if (event.key === 'Home') setActiveId(rows[0]?.id ?? '');
    else if (event.key === 'End') setActiveId(rows[rows.length - 1]?.id ?? '');
    else if (event.key === 'Enter' && current && !event.nativeEvent.isComposing) choose(current.target);
    else if (event.key === 'Escape') onClose();
    // The box is the only thing to focus: Tab would leave the dialog.
    else if (event.key !== 'Tab') return;
    event.preventDefault();
  };

  const status = useMemo(() => {
    if (searching && rows.length === 0) return 'Searching…';
    if (rows.length === 0) return query.trim() ? `Nothing found for ${query.trim()}` : 'Type to search';
    return `${rows.length} ${rows.length === 1 ? 'result' : 'results'}${searching ? ', still searching' : ''}`;
  }, [rows.length, searching, query]);

  return (
    <div className="fixed inset-0 z-[500] flex items-start justify-center bg-[var(--scrim)] px-4 pt-[14vh]" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-label="Search and commands" className="w-full max-w-[600px] overflow-hidden rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--paper)] shadow-[var(--shadow-float)]">
        <input
          ref={input}
          role="combobox"
          aria-expanded={rows.length > 0}
          aria-controls={listId}
          aria-activedescendant={current ? currentDomId : undefined}
          aria-autocomplete="list"
          aria-label="Search mail, events and contacts, or type a command"
          autoComplete="off"
          spellCheck={false}
          placeholder="Search mail, events and contacts, or type a command"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActiveId('');
          }}
          onKeyDown={onKeyDown}
          className="w-full border-b border-[var(--line)] bg-transparent px-5 py-4 text-[15px] text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]"
        />
        <div id={listId} role="listbox" aria-label="Results" className="max-h-[50vh] overflow-y-auto py-1.5">
          {GROUPS.map((group) => {
            const own = rows.filter((r) => r.group === group);
            if (own.length === 0) return null;
            return (
              <div key={group} role="group" aria-labelledby={`${id}-${group}`}>
                <div id={`${id}-${group}`} className="px-5 pb-1 pt-2 text-[11.5px] font-medium uppercase tracking-wide text-[var(--ink-2)]">
                  {group}
                </div>
                {own.map((row) => {
                  const selected = row.id === current?.id;
                  return (
                    <div
                      key={row.id}
                      id={optionId(row)}
                      role="option"
                      aria-selected={selected}
                      onMouseMove={() => !selected && setActiveId(row.id)}
                      onClick={() => choose(row.target)}
                      className={`flex cursor-pointer items-baseline gap-3 px-5 py-2 ${selected ? 'bg-[var(--coral-soft)]' : ''}`}
                    >
                      <span className="min-w-0 truncate text-[14px] text-[var(--ink)]">{row.label}</span>
                      {row.detail ? <span className="ml-auto flex-shrink-0 truncate text-[12.5px] text-[var(--ink-2)]">{row.detail}</span> : null}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>
        <p role="status" aria-live="polite" className="border-t border-[var(--line)] px-5 py-2 text-[12px] text-[var(--ink-2)]">
          {status}
        </p>
      </div>
    </div>
  );
}
