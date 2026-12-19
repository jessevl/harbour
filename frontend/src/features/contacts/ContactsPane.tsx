/**
 * @file ContactsPane.tsx
 * @description What Contacts puts in the section pane: the Family book's folders and Only mine's (with a lock), each with the number of cards in it counted on the device, "Not filed" while phones have added cards with no folder, Duplicates while there are any, and the Coming up card at the bottom ("Opa turns 74 on Sunday. Linde turns 9 on 2 December."). The open folder is the current row, in coral.
 * Used by: the section pane for Contacts (docked, floating and in the phone's drawer), as a lazy chunk.
 */
import { useMemo } from 'react';
import { useLocation } from '@tanstack/react-router';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import { nowIn } from '@/lib/calendarDates';
import { comingUpText, countOf, folderCounts } from '@/lib/contactsSelect';
import { useContactsStore } from '@/stores/contactsStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useUIStore } from '@/stores/uiStore';

const ROW = 'icon-hv flex h-[var(--tree-row-h)] min-w-0 items-center gap-[9px] rounded-[var(--radius-tree)] px-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const CURRENT = 'bg-[var(--coral-soft)] font-medium text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]';
const IDLE = 'text-[var(--ink)] hover:bg-[var(--hover)]';
const KICKER = 'flex items-center gap-1.5 px-2 pb-1 pt-3.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

function PaneRow({ href, label, line, count, current, onClick }: { href: string; label: string; line: LineName; count: number; current: boolean; onClick?: () => void }) {
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  return (
    <li>
      <AppLink
        href={href}
        aria-current={current ? 'page' : undefined}
        className={`${ROW} ${current ? CURRENT : IDLE}`}
        onClick={() => {
          onClick?.();
          setDrawerOpen(false);
        }}
      >
        <LineIcon name={line} size={18} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">{label}</span>
        <span className="text-[13px] tabular-nums text-[var(--ink-2)]">{count}</span>
      </AppLink>
    </li>
  );
}

export function ContactsPane() {
  const { pathname } = useLocation();
  const { books, cards, view, comingUp, duplicates } = useContactsStore();
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const onList = pathname === '/contacts';
  const groups = useMemo(
    () =>
      books.map((book) => {
        const { unfiled } = folderCounts(cards, book.id);
        return { book, unfiled, rows: book.folders.map((f) => ({ folder: f, count: countOf(cards.filter((c) => c.book === book.id && c.folder === f.id)) })) };
      }),
    [books, cards],
  );
  const text = comingUpText(comingUp, nowIn(tz).date);
  const choose = (book: string, folder: string) => () => useContactsStore.getState().setView({ book, folder });

  return (
    <div data-testid="contacts-pane">
      {groups.map(({ book, rows, unfiled }) => (
        <section key={book.id} aria-label={book.name}>
          <h3 className={KICKER}>
            {book.name}
            {!book.family ? <LineIcon name="lock" size={14} label /> : null}
          </h3>
          <ul className="flex flex-col gap-0.5">
            {rows.map(({ folder, count }) => (
              <PaneRow key={folder.id} href="/contacts" label={folder.name} line={folder.icon === 'family' ? 'family' : folder.icon === 'work' ? 'work' : folder.icon === 'contacts' ? 'contacts' : 'folder'} count={count.people + count.homes} current={onList && view?.book === book.id && view.folder === folder.id} onClick={choose(book.id, folder.id)} />
            ))}
            {unfiled > 0 ? <PaneRow href="/contacts" label="Not filed" line="folder" count={unfiled} current={onList && view?.book === book.id && view.folder === ''} onClick={choose(book.id, '')} /> : null}
          </ul>
        </section>
      ))}
      {duplicates.length > 0 ? (
        <section aria-label="Tidy up">
          <h3 className={KICKER}>Tidy up</h3>
          <ul className="flex flex-col gap-0.5">
            <PaneRow href="/contacts/duplicates" label="Duplicates" line="duplicates" count={duplicates.length} current={pathname === '/contacts/duplicates'} />
          </ul>
        </section>
      ) : null}
      {text ? (
        <section aria-label="Coming up" className="mx-0.5 mt-4 flex flex-col gap-1 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-3.5 py-3">
          <h3 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">Coming up</h3>
          <p className="text-[13px] leading-[1.5] text-[var(--ink)]">{text}</p>
        </section>
      ) : null}
    </div>
  );
}
