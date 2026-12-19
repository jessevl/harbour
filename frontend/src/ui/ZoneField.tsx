/**
 * @file ZoneField.tsx
 * @description A searchable time-zone field: type a city, a country or a common name ("New York", "Tokyo", "India", "Pacific") or a zone id and pick from the short list, each result reading "New York · UTC−5" (lib/zones). It calls `onPick` only with a zone the browser knows, so a half-typed word never becomes a zone; Enter picks the first result and the arrow keys move through them. An empty field is allowed where `clearable` is set (it picks no zone).
 * Used by: the event panel's time-zone row and the second-zone picker.
 */
import { useId, useMemo, useState, type KeyboardEvent } from 'react';
import { isZone } from '@/stores/calendarPrefsStore';
import { searchZones, zoneIds, zoneOption } from '@/lib/zones';

interface Props {
  value: string;
  onPick: (zone: string) => void;
  label: string;
  clearable?: boolean;
  disabled?: boolean;
  className?: string;
}

export function ZoneField({ value, onPick, label, clearable = false, disabled = false, className = '' }: Props) {
  const list = useId();
  const [typed, setTyped] = useState<string | null>(null);
  const [active, setActive] = useState(0);
  const results = useMemo(() => (typed === null ? [] : searchZones(typed).filter((option) => isZone(option.id))), [typed]);
  const shown = value !== '' && isZone(value) ? zoneOption(value).label : value;
  const pick = (id: string) => {
    onPick(id);
    setTyped(null);
    setActive(0);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && results.length > 0) {
      event.preventDefault();
      setActive((active + 1) % results.length);
    } else if (event.key === 'ArrowUp' && results.length > 0) {
      event.preventDefault();
      setActive((active + results.length - 1) % results.length);
    } else if (event.key === 'Enter' && typed !== null) {
      event.preventDefault();
      event.stopPropagation();
      const option = results[active];
      if (option) pick(option.id);
      else if (typed === '' && clearable) pick('');
    } else if (event.key === 'Escape' && typed !== null) {
      event.stopPropagation();
      setTyped(null);
    }
  };
  return (
    <div className={`relative min-w-0 ${className}`}>
      <input
        role="combobox"
        aria-label={label}
        aria-expanded={results.length > 0}
        aria-controls={list}
        aria-autocomplete="list"
        value={typed ?? shown}
        onChange={(event) => {
          setTyped(event.target.value);
          setActive(0);
          if (event.target.value === '' && clearable) pick('');
          // A whole zone id, typed or pasted, is a pick at once.
          else if (zoneIds().includes(event.target.value) && isZone(event.target.value)) pick(event.target.value);
        }}
        onFocus={(event) => event.target.select()}
        onKeyDown={onKeyDown}
        onBlur={() => setTyped(null)}
        placeholder="City or country"
        autoComplete="off"
        spellCheck={false}
        disabled={disabled}
        className="h-8 w-full min-w-0 rounded-lg border border-[var(--line)] bg-transparent px-2 text-[13.5px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      />
      {results.length > 0 ? (
        <ul id={list} role="listbox" aria-label={`${label} results`} className="absolute inset-x-0 top-full z-50 mt-1 flex max-h-64 flex-col overflow-y-auto rounded-[12px] border border-[var(--line)] bg-[var(--paper)] p-1 shadow-[var(--shadow-float)]">
          {results.map((option, index) => (
            <li key={option.id} role="option" aria-selected={index === active}>
              {/* The pointer is pressed before the field loses focus, so the pick lands before the list closes. */}
              <button type="button" tabIndex={-1} onMouseDown={(event) => event.preventDefault()} onClick={() => pick(option.id)} title={option.id} className={`flex min-h-8 w-full items-center rounded-lg px-2 text-left text-[13px] text-[var(--ink)] ${index === active ? 'bg-[var(--hover)]' : 'hover:bg-[var(--hover)]'}`}>
                {option.label}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
