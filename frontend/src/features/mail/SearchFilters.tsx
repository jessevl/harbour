/**
 * @file SearchFilters.tsx
 * @description The filters over the search results: **From** (a contact picked from the suggestions, or an address or part of one typed and taken with Enter), **Has attachment**, **Unread** and **Starred**, the date range on its own row (**Received from** and **Received before**, the app's date fields, with "Last 7 days", "Last 30 days" and "This year"), and **Account** (only with more than one account). To and In, typed in the search field (`to:`, `in:`), show as chips that can be taken off, as From does. Each change goes up to the route, which holds the filters in its URL.
 * Used by: SearchResults.
 */
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { ChromeIcon, Select } from '@frameer/components';
import { searchRecipients } from '@/api/composeApi';
import type { RecipientHit } from '@/api/composeTypes';
import { DateField } from '@frameer/components/ui/date';
import { addDays } from '@/lib/calendarDates';
import type { MailFilters } from '@/lib/mailSearchQuery';
import { useToday } from '@/lib/useToday';

const CHIP = 'inline-flex h-[30px] items-center gap-1.5 rounded-full px-3 text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function FromPicker({ from, onChange }: { from: string; onChange: (from: string) => void }) {
  const [text, setText] = useState('');
  const [hits, setHits] = useState<RecipientHit[]>([]);
  const [active, setActive] = useState(0);
  const token = useRef(0);
  const listId = useId();
  const people = hits.filter((h) => h.kind === 'person' && h.address !== '');

  useEffect(() => {
    const query = text.trim();
    const mine = ++token.current;
    if (query.length < 2) return;
    const timer = setTimeout(() => {
      searchRecipients(query).then(
        (found) => {
          if (mine === token.current) {
            setHits(found);
            setActive(0);
          }
        },
        () => undefined,
      );
    }, 150);
    return () => clearTimeout(timer);
  }, [text]);

  const take = (value: string) => {
    const v = value.trim();
    if (v) onChange(v);
    setText('');
    setHits([]);
  };
  const open = text.trim().length >= 2 && people.length > 0;

  if (from) {
    return (
      <span className={`${CHIP} bg-[var(--active)] pr-1.5 text-[var(--ink)]`}>
        From {from}
        <button type="button" aria-label={`Remove the From filter ${from}`} onClick={() => onChange('')} className="flex h-5 w-5 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          <ChromeIcon name="close" size={12} />
        </button>
      </span>
    );
  }
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && open) {
      event.preventDefault();
      setActive((i) => Math.min(people.length - 1, i + 1));
    } else if (event.key === 'ArrowUp' && open) {
      event.preventDefault();
      setActive((i) => Math.max(0, i - 1));
    } else if (event.key === 'Enter') {
      event.preventDefault();
      const hit = open ? people[active] : undefined;
      take(hit ? hit.address : text);
    } else if (event.key === 'Escape' && open) {
      event.stopPropagation();
      setHits([]);
    }
  };
  return (
    <span className="relative">
      <input
        role="combobox"
        aria-label="From"
        aria-expanded={open}
        aria-controls={`${listId}-list`}
        aria-autocomplete="list"
        aria-activedescendant={open ? `${listId}-${active}` : undefined}
        placeholder="From"
        value={text}
        onChange={(event) => setText(event.target.value)}
        onKeyDown={onKeyDown}
        className="h-[30px] w-[150px] rounded-full border border-[var(--line-2)] bg-transparent px-3 text-[12.5px] text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:text-base"
      />
      {open ? (
        <ul id={`${listId}-list`} role="listbox" aria-label="From suggestions" className="absolute left-0 top-[34px] z-30 w-[min(320px,80vw)] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]">
          {people.map((hit, index) => (
            <li
              key={hit.address}
              id={`${listId}-${index}`}
              role="option"
              aria-selected={index === active}
              onMouseDown={(event) => {
                event.preventDefault();
                take(hit.address);
              }}
              className={`flex cursor-pointer flex-col rounded-md px-3 py-1.5 text-[13.5px] ${index === active ? 'bg-[var(--hover)]' : ''}`}
            >
              <span className="font-medium text-[var(--ink)]">{hit.name}</span>
              <span className="text-xs text-[var(--ink-2)]">{hit.address}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </span>
  );
}

interface Props {
  filters: MailFilters;
  /** The accounts to choose from; the Account filter shows only with more than one. */
  accounts: readonly { id: string; address: string; name: string }[];
  onChange: (next: MailFilters) => void;
}

/** A filter typed in the field (To, In): a chip that says it, with a button that takes it off. */
function SetChip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className={`${CHIP} bg-[var(--active)] pr-1.5 text-[var(--ink)]`}>
      {label}
      <button type="button" aria-label={`Remove the filter ${label}`} onClick={onRemove} className="flex h-5 w-5 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <ChromeIcon name="close" size={12} />
      </button>
    </span>
  );
}

/** A filter that is on or off. */
function Toggle({ on, label, onToggle }: { on: boolean; label: string; onToggle: () => void }) {
  return (
    <button type="button" aria-pressed={on} onClick={onToggle} className={`${CHIP} ${on ? 'bg-[var(--active)] text-[var(--ink)]' : 'border border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}>
      {label}
    </button>
  );
}

/** The ready ranges of the date row: the last 7 or 30 days, and this year so far. */
function quickRange(id: 'week' | 'month' | 'year', today: string): { after: string; before: string } {
  if (id === 'year') return { after: `${today.slice(0, 4)}-01-01`, before: '' };
  return { after: addDays(today, id === 'week' ? -7 : -30), before: '' };
}

/** The date range on its own row: received on a day or later, and before a day (the app's date field, not the browser's). A day after the other end is not taken. */
function DateRange({ after, before, onChange }: { after: string; before: string; onChange: (range: { after: string; before: string }) => void }) {
  const today = useToday();
  const quick = (id: 'week' | 'month' | 'year', label: string) => {
    const range = quickRange(id, today);
    const on = after === range.after && before === '';
    return <Toggle key={id} on={on} label={label} onToggle={() => onChange(on ? { after: '', before: '' } : range)} />;
  };
  return (
    <div role="group" aria-label="Received" className="flex w-full flex-wrap items-end gap-2 text-[12.5px] text-[var(--ink-2)]">
      <DateField label="Received from" today={today} value={after || null} max={before ? addDays(before, -1) : undefined} clearable onChange={(day) => onChange({ after: day ?? '', before })} className="w-[170px]" labelClassName="normal-case tracking-normal text-xs font-normal" />
      <DateField label="Received before" today={today} value={before || null} min={after ? addDays(after, 1) : undefined} clearable onChange={(day) => onChange({ after, before: day ?? '' })} className="w-[170px]" labelClassName="normal-case tracking-normal text-xs font-normal" />
      <span className="flex flex-wrap items-center gap-2 pb-0.5">
        {quick('week', 'Last 7 days')}
        {quick('month', 'Last 30 days')}
        {quick('year', 'This year')}
      </span>
    </div>
  );
}

export function SearchFilters({ filters, accounts, onChange }: Props) {
  return (
    <div role="group" aria-label="Search filters" className="flex flex-wrap items-center gap-2">
      <FromPicker from={filters.from} onChange={(from) => onChange({ ...filters, from })} />
      {filters.to ? <SetChip label={`To ${filters.to}`} onRemove={() => onChange({ ...filters, to: '' })} /> : null}
      {filters.in ? <SetChip label={`In ${filters.in}`} onRemove={() => onChange({ ...filters, in: '' })} /> : null}
      <Toggle on={filters.has} label="Has attachment" onToggle={() => onChange({ ...filters, has: !filters.has })} />
      <Toggle on={filters.unread} label="Unread" onToggle={() => onChange({ ...filters, unread: !filters.unread })} />
      <Toggle on={filters.starred} label="Starred" onToggle={() => onChange({ ...filters, starred: !filters.starred })} />
      <DateRange
        after={filters.after}
        before={filters.before}
        onChange={(range) => {
          // A range the wrong way round asks for nothing; the end just moved is dropped instead.
          if (range.after && range.before && range.after >= range.before) return;
          onChange({ ...filters, ...range });
        }}
      />
      {accounts.length > 1 ? (
        <div className="w-[170px]">
          <Select aria-label="Account" fullWidth size="sm" value={filters.account} onChange={(account) => onChange({ ...filters, account })} options={[{ value: '', label: 'All accounts' }, ...accounts.map((a) => ({ value: a.id, label: a.name || a.address }))]} />
        </div>
      ) : null}
    </div>
  );
}
