/**
 * @file RecipientField.tsx
 * @description One address row of a mail (To, Cc, Bcc): the chosen recipients as chips, a home as "The de Vries home · Wil, Silke" so a person writes to a household once, and a field that suggests homes and people from the Family book, Only mine and the last 90 days as they type. An address typed in full ("wil@example.org", "Wil <wil@example.org>") is taken with Enter, a comma or a semicolon; a pasted list becomes chips at once (lib/recipientText); when the field loses focus what is left becomes chips too, and in compose (`invalid="chip"`) text that is not an address becomes a marked chip that Send refuses (a press on it puts it back in the field to correct). Backspace on an empty field takes the last chip off.
 * Used by: the compose view and the event panel's guests (moved to ui so both features share it).
 */
import { useEffect, useId, useRef, useState, type ClipboardEvent, type KeyboardEvent, type ReactNode } from 'react';
import { ChromeIcon, useContextMenu } from '@frameer/components';
import { searchRecipients } from '@/api/composeApi';
import type { Recipient, RecipientHit } from '@/api/composeTypes';
import { isHome, memberLine } from '@/lib/compose';
import { rankHits } from '@/lib/recipientRank';
import { invalidRecipient, isInvalidRecipient, looksLikeRecipients, readRecipients } from '@/lib/recipientText';
import { addressHint } from '@/lib/dnd/dropRules';
import type { RecipientSlot } from '@/lib/dnd/payload';
import { dragSourceProps, useDropTarget } from '@/lib/dnd/useDnd';
import { PersonAvatar } from '@/ui/PersonAvatar';

function toRecipient(hit: RecipientHit): Recipient {
  return hit.kind === 'home' ? { name: hit.name, address: '', card: '', home: hit.home, members: hit.members } : { name: hit.name, address: hit.address, card: hit.card, home: '', members: [] };
}

const same = (a: Recipient, b: Recipient): boolean => (isHome(a) ? a.home === b.home : a.address.toLowerCase() === b.address.toLowerCase());

const SLOT_LABEL: Record<RecipientSlot, string> = { to: 'To', cc: 'Cc', bcc: 'Bcc' };

/** A chip. In To, Cc and Bcc a person's chip is dragged to another of them, and its menu offers the same without a pointer. */
function Chip({ recipient, onRemove, onEdit, slot, onMoveTo }: { recipient: Recipient; onRemove: () => void; onEdit: () => void; slot?: RecipientSlot | undefined; onMoveTo?: ((to: RecipientSlot) => void) | undefined }) {
  const home = isHome(recipient);
  const invalid = isInvalidRecipient(recipient);
  const sub = memberLine(recipient);
  const movable = slot !== undefined && onMoveTo !== undefined && !home && !invalid;
  const menu = useContextMenu(
    () => (['to', 'cc', 'bcc'] as const).filter((to) => to !== slot).map((to) => ({ id: `move-${to}`, label: `Move to ${SLOT_LABEL[to]}`, onClick: () => onMoveTo?.(to) })),
    { label: `Actions for ${recipient.name || recipient.address}` },
  );
  const drag = movable ? dragSourceProps({ kind: 'address', name: recipient.name, address: recipient.address, from: slot }) : {};
  return (
    <li
      data-testid="recipient"
      data-invalid={invalid ? 'true' : undefined}
      {...(movable ? menu.triggerProps : {})}
      {...drag}
      className={`inline-flex h-[30px] max-w-full items-center gap-1.5 whitespace-nowrap rounded-full py-0 pl-1 pr-1.5 text-[13.5px] font-medium ${invalid ? 'bg-[var(--color-danger-bg)] pl-3 text-[var(--color-danger-fg)] shadow-[inset_0_0_0_1px_var(--color-danger-border)]' : 'bg-[var(--paper-2)] shadow-[inset_0_0_0_1px_var(--line-2)]'}`}
    >
      {invalid ? null : home ? (
        <span className="flex -space-x-1.5">
          {recipient.members.slice(0, 2).map((m) => (
            <PersonAvatar key={m.address} initial={(m.name || m.address).charAt(0).toUpperCase()} hue="green" size={22} />
          ))}
        </span>
      ) : (
        <PersonAvatar initial={(recipient.name || recipient.address).charAt(0).toUpperCase()} hue="gray" size={22} />
      )}
      {invalid ? (
        <button type="button" onClick={onEdit} title="Not an e-mail address: press to correct it" aria-label={`${recipient.address} is not an e-mail address. Correct it`} className="min-w-0 truncate rounded outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          {recipient.address}
        </button>
      ) : (
        <span className="min-w-0 truncate">{recipient.name || recipient.address}</span>
      )}
      {sub ? <span className="text-xs font-normal text-[var(--ink-2)]">{sub}</span> : null}
      <button type="button" aria-label={`Remove ${recipient.name || recipient.address}`} onClick={onRemove} className="flex h-5 w-5 shrink-0 max-md:h-11 max-md:w-11 max-md:-my-[7px] max-md:-mr-2 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <ChromeIcon name="close" size={12} />
      </button>
      {movable ? menu.menu : null}
    </li>
  );
}

interface Props {
  label: string;
  value: readonly Recipient[];
  onChange: (next: Recipient[]) => void;
  /** Shown on the right of the row (the Cc and Bcc switches). */
  trailing?: ReactNode;
  autoFocus?: boolean;
  /** The empty input's hint (the event panel's "Add a guest"). */
  placeholder?: string;
  /** Which of To, Cc and Bcc this is: it takes a contact or an address dropped on it, and its chips move between them. */
  slot?: RecipientSlot;
  /** A person came from a drop or a chip's menu: the owner of all three fields adds it here and takes it out of `from`. Without it the person is added to this field only. */
  onTake?: (recipient: Recipient, slot: RecipientSlot, from: RecipientSlot | undefined) => void;
  /** What happens to text that is not an address when the field loses focus: `chip` makes a marked chip (compose, where Send refuses it), `keep` leaves it in the field (the default). */
  invalid?: 'chip' | 'keep';
}

export function RecipientField({ label, value, onChange, trailing, autoFocus, placeholder, slot, onTake, invalid = 'keep' }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const [text, setText] = useState('');
  const [hits, setHits] = useState<RecipientHit[]>([]);
  const [active, setActive] = useState(0);
  const token = useRef(0);
  const listId = useId();
  const choices = rankHits(hits, text).filter((h) => !value.some((v) => same(v, toRecipient(h))));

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

  /** Adds recipients not already there; `rest` is what stays in the field. */
  const addAll = (people: readonly Recipient[], rest = '') => {
    const next = [...value];
    for (const r of people) if (!next.some((v) => same(v, r))) next.push(r);
    if (next.length !== value.length) onChange(next);
    setText(rest);
    setHits([]);
  };
  const add = (recipient: Recipient) => addAll([recipient]);
  /** Enter, a comma or a semicolon: the typed text becomes chips when all of it reads as addresses. */
  const takeTyped = (): boolean => {
    const read = readRecipients(text);
    if (read.invalid.length > 0 || read.people.length === 0) return false;
    addAll(read.people);
    return true;
  };
  /** Leaving the field: what reads as addresses becomes chips, and the rest a marked chip or the field's text. */
  const takeAll = () => {
    const read = readRecipients(text);
    if (invalid === 'chip') addAll([...read.people, ...read.invalid.map(invalidRecipient)]);
    else addAll(read.people, read.invalid.join(', '));
  };
  const onPaste = (event: ClipboardEvent<HTMLInputElement>) => {
    const pasted = event.clipboardData.getData('text');
    if (!looksLikeRecipients(pasted)) return;
    event.preventDefault();
    const read = readRecipients(`${text}${text.trim() === '' ? '' : ', '}${pasted}`);
    addAll(read.people, read.invalid.join(', '));
  };
  const open = text.trim().length >= 2 && choices.length > 0;

  const drop = useDropTarget({
    id: `recipients:${slot ?? label}`,
    verdict: (payload) => {
      if (!slot || (payload.kind !== 'contact' && payload.kind !== 'address')) return null;
      const present = value.some((v) => v.address !== '' && v.address.toLowerCase() === payload.address.toLowerCase());
      return addressHint(slot, payload.kind === 'address' ? payload.from : undefined, present, payload.name || payload.address);
    },
    onDrop: (payload) => {
      if (!slot || (payload.kind !== 'contact' && payload.kind !== 'address')) return;
      const person: Recipient = { name: payload.name, address: payload.address, card: '', home: '', members: [] };
      if (onTake) onTake(person, slot, payload.kind === 'address' ? payload.from : undefined);
      else add(person);
    },
  });

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && open) {
      event.preventDefault();
      setActive((i) => Math.min(choices.length - 1, i + 1));
    } else if (event.key === 'ArrowUp' && open) {
      event.preventDefault();
      setActive((i) => Math.max(0, i - 1));
    } else if (event.key === 'Enter' || event.key === ',' || event.key === ';') {
      const typed = text.trim();
      if (event.key === 'Enter' && open && readRecipients(typed).people.length === 0) {
        event.preventDefault();
        const hit = choices[active];
        if (hit) add(toRecipient(hit));
      } else if (typed !== '' && takeTyped()) {
        event.preventDefault();
      }
    } else if (event.key === 'Escape' && open) {
      event.stopPropagation();
      setHits([]);
    } else if (event.key === 'Backspace' && text === '' && value.length > 0) {
      onChange(value.slice(0, -1));
    }
  };

  return (
    <div className="relative flex min-h-12 items-center gap-2.5 max-md:min-h-0 max-md:items-start max-md:gap-1.5 border-b border-[var(--line)] py-1.5" data-testid={`field-${label.toLowerCase()}`} {...drop}>
      <label htmlFor={`${listId}-input`} className="w-[52px] max-md:w-9 max-md:pt-[9px] flex-shrink-0 text-[13px] text-[var(--ink-2)]">
        {label}
      </label>
      <ul aria-label={`${label} recipients`} className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
        {value.map((recipient) => (
          <Chip
            key={isHome(recipient) ? recipient.home : recipient.address}
            recipient={recipient}
            onRemove={() => onChange(value.filter((v) => !same(v, recipient)))}
            onEdit={() => {
              onChange(value.filter((v) => !same(v, recipient)));
              setText(recipient.address);
              input.current?.focus();
            }}
            slot={slot}
            onMoveTo={slot && onTake ? (to) => onTake(recipient, to, slot) : undefined}
          />
        ))}
        <li className={`min-w-[140px] flex-1 ${value.length > 0 ? 'max-md:min-w-[20px]' : 'max-md:min-w-[72px]'}`}>
          <input
            ref={input}
            id={`${listId}-input`}
            role="combobox"
            aria-expanded={open}
            aria-controls={`${listId}-list`}
            aria-autocomplete="list"
            aria-activedescendant={open ? `${listId}-${active}` : undefined}
            autoFocus={autoFocus}
            placeholder={placeholder}
            value={text}
            onChange={(event) => setText(event.target.value)}
            onKeyDown={onKeyDown}
            onPaste={onPaste}
            onBlur={() => {
              if (text.trim() !== '') takeAll();
            }}
            className={`h-8 max-md:h-11 w-full bg-transparent text-sm max-md:text-base text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]`}
          />
        </li>
      </ul>
      {trailing ? <div className="max-md:self-start max-md:-mt-[5px]">{trailing}</div> : null}
      {open ? (
        <ul id={`${listId}-list`} role="listbox" aria-label={`${label} suggestions`} className="absolute left-[62px] top-[44px] z-30 w-[min(420px,90%)] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]">
          {choices.map((hit, index) => (
            <li
              key={`${hit.kind}-${hit.home || hit.address}`}
              id={`${listId}-${index}`}
              role="option"
              aria-selected={index === active}
              onMouseDown={(event) => {
                event.preventDefault();
                add(toRecipient(hit));
              }}
              className={`flex cursor-pointer flex-col rounded-md px-3 py-1.5 text-[13.5px] ${index === active ? 'bg-[var(--hover)]' : ''}`}
            >
              <span className="font-medium text-[var(--ink)]">{hit.name}</span>
              <span className="text-xs text-[var(--ink-2)]">{hit.kind === 'home' ? hit.members.map((m) => m.name).join(', ') : [hit.address, ...hit.homes].join(' · ')}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
