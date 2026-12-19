/**
 * @file useContactsView.ts
 * @description What the contacts page shows, derived in one place from the store: the folder's cards (or, while searching, the matches in both books) after filter and sort, the card that is open (the first one on a wide screen until one is chosen), the folder's name, and the counts of the rows (the chips, the crumb and the status line) with who sees the book.
 * Used by: the contacts page.
 */
import { useMemo } from 'react';
import type { Card } from '@/api/davTypes';
import { byKind, countOf, inView, listedOf, searchCards, sharedWords, sortCards } from '@/lib/contactsSelect';
import { useContactsStore } from '@/stores/contactsStore';

export function useContactsView(autoOpen: boolean) {
  const { books, cards, view, filter, query, sort, selectedId } = useContactsStore();
  return useMemo(() => {
    const searching = query.trim() !== '';
    const book = books.find((b) => b.id === view?.book);
    const folder = book?.folders.find((f) => f.id === view?.folder);
    const inFolder = searching ? searchCards(cards, query) : view ? inView(cards, { book: view.book, folder: view.folder }) : [];
    // A member shows under their home, as in the design; a search still finds them.
    const listed = searching ? inFolder : listedOf(inFolder);
    const shown = sortCards(byKind(listed, filter), sort);
    const selected: Card | undefined = cards.find((c) => c.id === selectedId) ?? (autoOpen ? (shown.find((c) => c.kind === 'group') ?? shown[0]) : undefined);
    const title = searching ? `Matches for “${query.trim()}”` : view?.folder === '' ? 'Not filed' : (folder?.name ?? book?.name ?? 'Contacts');
    return { searching, book, folder, listed, shown, selected, title, counts: countOf(listed), shared: sharedWords(book), readOnly: book?.readOnly === true };
  }, [books, cards, view, filter, query, sort, selectedId, autoOpen]);
}
