/**
 * @file ContactPicker.tsx
 * @description Chooses a contact of the Family book to hold care: a search field over the book's people and a short list of matches, each with the address Harbour mails or the words that it has none (such a contact is simply not mailed). A pick hands back the card's id as the care names it, its name and its address. Nothing is created: a contact is a card that is already there. The cards are read once, when the picker opens.
 * Used by: the event panel's Who does it (HandoffFields) and Add care (AddCareForm).
 */
import { useEffect, useMemo, useState } from 'react';
import { Input } from '@frameer/components';
import type { CareContact } from '@/api/careApi';
import { getFamilyCards } from '@/api/contactsApi';
import type { Card } from '@/api/davTypes';
import { careIdOfCard } from '@/lib/careContacts';

const SHOWN = 6;

interface Props {
  /** Ids of contacts already offered, which the list leaves out. */
  exclude?: readonly string[];
  onPick: (contact: CareContact) => void;
  onClose: () => void;
}

function addressOf(card: Card): string {
  const emails = card.emails ?? [];
  return (emails.find((e) => e.pref) ?? emails[0])?.value ?? '';
}

export function ContactPicker({ exclude = [], onPick, onClose }: Props) {
  const [cards, setCards] = useState<Card[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [query, setQuery] = useState('');

  useEffect(() => {
    let live = true;
    getFamilyCards()
      .then((found) => live && setCards(found))
      .catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, []);

  const matches = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return (cards ?? [])
      .filter((c) => c.kind === 'individual' && c.name.full.trim() !== '' && !exclude.includes(careIdOfCard(c.uid)))
      .filter((c) => needle === '' || c.name.full.toLowerCase().includes(needle))
      .sort((a, b) => a.name.full.localeCompare(b.name.full));
  }, [cards, query, exclude]);

  return (
    <div role="group" aria-label="Choose a contact" className="flex min-w-0 flex-col gap-1.5 rounded-[12px] border border-[var(--line-2)] bg-[var(--paper-2)] p-2">
      <Input label="Search the Family book" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Name" autoComplete="off" autoFocus />
      {failed ? (
        <p role="alert" className="text-[13px] text-[var(--hue-red-ink)]">
          The Family book could not be read. Try again.
        </p>
      ) : cards === null ? (
        <p className="text-[13px] text-[var(--ink-2)]">Reading the Family book…</p>
      ) : matches.length === 0 ? (
        <p className="text-[13px] text-[var(--ink-2)]">{query.trim() === '' ? 'No more people in the Family book.' : `Nobody in the Family book is called “${query.trim()}”.`}</p>
      ) : (
        <ul className="flex flex-col">
          {matches.slice(0, SHOWN).map((card) => {
            const address = addressOf(card);
            return (
              <li key={card.id}>
                <button
                  type="button"
                  onClick={() => onPick({ id: careIdOfCard(card.uid), name: card.name.full, email: address })}
                  className="flex min-h-[40px] w-full min-w-0 flex-col items-start justify-center rounded-[10px] px-2 py-1 text-left outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                >
                  <span className="max-w-full truncate text-[13.5px] font-medium text-[var(--ink)]">{card.name.full}</span>
                  <span className="max-w-full truncate text-[12px] text-[var(--ink-2)]">{address || 'No e-mail address: Harbour will not mail them'}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {matches.length > SHOWN ? <p className="text-[12px] text-[var(--ink-2)]">{`${matches.length - SHOWN} more: type to narrow the list.`}</p> : null}
      <div className="flex justify-end">
        <button type="button" onClick={onClose} className="h-7 rounded-full px-3 text-[12.5px] font-medium text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Cancel
        </button>
      </div>
    </div>
  );
}
