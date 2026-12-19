/**
 * @file ContactList.tsx
 * @description The list: the All / Homes / People chips with their counts, then the homes and the people of the folder under their kickers. A home shows its members' avatars and "Linde’s family · Nina’s friend"; a person shows their title or organisation. The open card has the coral selection fill. On a phone a row swipes: right calls its first number, left writes a mail to the person or the home (Harbour's compose for someone with mail in Harbour, else a mailto link: useWriteTo; SwipeRow, and the row menu has Call and Write a mail as the visible ways). Everything is read from the cards the device holds, so it works offline and follows an edit at once. Until the book is loaded the rows' place shows placeholder bars, and a load that failed with nothing held says so with Try again; an empty list says which empty it is: a search without matches, a filter that hides every row, or a folder with nothing in it yet.
 * Used by: the contacts page (desktop and phone).
 */
import { useMemo } from 'react';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { ContactBook } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { byKind, countOf, homeLine, isHome, personLine, type KindFilter } from '@/lib/contactsSelect';
import { SwipeRow } from '@/ui/SwipeRow';
import { reachOf } from './contactMenu';
import { AvatarStack, BorderedList, CardAvatar, Kicker } from './parts';
import { dragSourceProps } from '@/lib/dnd/useDnd';
import { useContactMenus } from './useContactMenus';
import { LoadState } from '@/ui/LoadState';
import { QuietEmpty } from '@/ui/QuietEmpty';
import { telHref } from '@/lib/contactLinks';
import { recipientsOf } from '@/lib/contactRecipients';
import { useWriteTo } from './useWriteTo';

const CHIP = 'inline-flex h-8 max-md:h-11 items-center gap-1.5 rounded-full border px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function Row({ card, line, selected, onOpen, menu, onWrite, children }: { card: Card; line: string; selected: boolean; onOpen: (id: string) => void; menu: (card: Card) => ContextMenuItem[]; onWrite?: () => void; children: React.ReactNode }) {
  const context = useContextMenu(() => menu(card), { label: `Actions for ${card.name.full}` });
  const phone = useIsMobile();
  const { email, phone: number } = reachOf(card);
  // A person with an address can be dropped on the rail's Mail button to write to them.
  const drag = email && card.kind === 'individual' ? dragSourceProps({ kind: 'contact', name: card.name.full, address: email }) : {};
  return (
    <li className={`group relative ${selected ? 'bg-[var(--coral-soft)]' : ''} ${context.isOpen ? 'shadow-[inset_0_0_0_1px_var(--coral-line)]' : ''}`} {...context.triggerProps} {...drag}>
      <SwipeRow
        disabled={!phone}
        start={number ? { label: 'Call', icon: 'phone', onAct: () => void (window.location.href = telHref(number)) } : undefined}
        end={onWrite ? { label: 'Mail', icon: 'mail', onAct: onWrite } : undefined}
      >
      <button
        type="button"
        onClick={() => onOpen(card.id)}
        aria-current={selected ? 'true' : undefined}
        className="flex min-h-[58px] w-full items-center gap-3 px-3.5 py-2 max-sm:px-3 text-left outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)]"
      >
        {children}
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold text-[var(--ink)]">{card.name.full}</span>
          {line ? <span className="block truncate text-[12.5px] text-[var(--ink-2)]">{line}</span> : null}
        </span>
      </button>
      </SwipeRow>
      <button
        type="button"
        aria-label={`Actions for ${card.name.full}`}
        aria-haspopup="menu"
        onClick={(event) => context.open(event.currentTarget)}
        className="absolute right-2 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full bg-[var(--paper)] text-[var(--ink-2)] opacity-0 shadow-[inset_0_0_0_1px_var(--line-2)] outline-none focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] group-hover:opacity-100 max-sm:hidden"
      >
        <LineIcon name="more" size={16} inherit />
      </button>
      {context.menu}
    </li>
  );
}

export interface ContactListProps {
  /** The cards of the folder, after search, filter and sort. */
  cards: readonly Card[];
  /** The rows of the folder before the filter (a member under their home is not a row): the chips count these. */
  listed: readonly Card[];
  allCards: readonly Card[];
  people: readonly Person[];
  filter: KindFilter;
  selectedId: string | null;
  onFilter: (filter: KindFilter) => void;
  onOpen: (id: string) => void;
  /** The address books, for Move to… and for who may delete. */
  books: readonly ContactBook[];
  /** A card was deleted from its menu. */
  onGone: (id: string) => void;
  title: string;
  /** The book has been read (from the device or the server); before that the rows' place shows placeholders. */
  loaded: boolean;
  /** Nothing is held and the server could not be reached. */
  failed: boolean;
  onRetry: () => void;
  /** The list shows the matches of a search. */
  searching: boolean;
}

/** The empty list in words: a search without matches, a filter that hides every row, or a folder with nothing yet. */
function Empty({ searching, filter, hidden }: { searching: boolean; filter: KindFilter; hidden: number }) {
  if (searching) return <QuietEmpty section="contacts" title="No matches">No home or person in either book matches the search.</QuietEmpty>;
  if (hidden > 0) return <QuietEmpty section="contacts" title={filter === 'homes' ? 'No homes here' : 'No people here'}>All shows the {hidden === 1 ? 'one card' : `${hidden} cards`} of this folder.</QuietEmpty>;
  return <QuietEmpty section="contacts" title="Nothing here yet">New contact adds a person or a home.</QuietEmpty>;
}

export function ContactList({ cards, listed, allCards, people, filter, selectedId, onFilter, onOpen, books, onGone, title, loaded, failed, onRetry, searching }: ContactListProps) {
  const byId = useMemo(() => new Map(allCards.map((c) => [c.id, c])), [allCards]);
  const { menuFor } = useContactMenus({ books, byId, onOpen, onGone });
  const writeTo = useWriteTo();
  const writer = (card: Card) => {
    const to = recipientsOf(card, byId);
    return to.length > 0 ? () => void writeTo(to) : undefined;
  };
  const personName = (id: string) => people.find((p) => p.id === id)?.name ?? '';
  const counts = countOf(listed);
  const shown = byKind(cards, filter);
  const homes = shown.filter(isHome);
  const folks = shown.filter((c) => !isHome(c));
  const chip = (id: KindFilter, label: string, count: number, icon?: 'family' | 'people') => (
    <button key={id} type="button" aria-pressed={filter === id} onClick={() => onFilter(id)} className={`${CHIP} ${filter === id ? 'border-[var(--line-2)] bg-[var(--paper-3)] text-[var(--ink)]' : 'border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}>
      {icon ? <LineIcon name={icon} size={16} /> : null}
      {label}
      <span className="rounded-full bg-[var(--paper-3)] px-1.5 text-[11px] tabular-nums text-[var(--ink-2)]">{count}</span>
    </button>
  );
  return (
    <section aria-label={title} className="flex min-h-0 flex-col gap-2.5 px-4 pb-24 pt-4 max-sm:px-3" data-testid="contact-list">
      <div role="group" aria-label="Show" className="flex flex-wrap gap-1.5">
        {chip('all', 'All', counts.homes + counts.people)}
        {chip('homes', 'Homes', counts.homes, 'family')}
        {chip('people', 'People', counts.people, 'people')}
      </div>
      {!loaded && shown.length === 0 ? (
        <LoadState failed={failed} label="Loading the address book" message="The address book could not be loaded." offline="Not on this device yet. The address book comes when you are back online." onRetry={onRetry} compact />
      ) : shown.length === 0 ? (
        <Empty searching={searching} filter={filter} hidden={counts.homes + counts.people} />
      ) : null}
      {homes.length > 0 ? (
        <>
          <Kicker className="px-0.5 pt-1.5">Homes</Kicker>
          <BorderedList label="Homes">
            {homes.map((home) => {
              const members = (home.members ?? []).map((m) => (m.id ? byId.get(m.id) : undefined)).filter((c): c is Card => c !== undefined);
              return (
                <Row key={home.id} card={home} line={homeLine(home, byId, personName)} selected={selectedId === home.id} onOpen={onOpen} menu={menuFor} onWrite={writer(home)}>
                  <AvatarStack cards={members.length > 0 ? members : [home]} people={people} />
                </Row>
              );
            })}
          </BorderedList>
        </>
      ) : null}
      {folks.length > 0 ? (
        <>
          <Kicker className="px-0.5 pt-1.5">People</Kicker>
          <BorderedList label="People">
            {folks.map((card) => (
              <Row key={card.id} card={card} line={personLine(card)} selected={selectedId === card.id} onOpen={onOpen} menu={menuFor} onWrite={writer(card)}>
                <CardAvatar card={card} people={people} />
              </Row>
            ))}
          </BorderedList>
        </>
      ) : null}
    </section>
  );
}
