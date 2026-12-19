/**
 * @file contactsStore.ts
 * @description The address book's state: the books with their folders, every card of both books as the device holds them (kept whole in IndexedDB and synced with `GET /api/contacts/changes`, again on each `contacts/<book>` message), which folder the list shows, the All / Homes / People filter, the search text, the sort, the card that is open, Coming up and the duplicate groups. The screen counts as loaded as soon as the device has been read and holds cards (or the books and folders kept from the last visit); a device that holds nothing is loaded once the server's cards are in, so an empty list means an empty book, never one still on its way. When the server cannot be reached and the device holds nothing, the store is `failed`, and `retry` starts again (`attempt` restarts the sync in ContactsLayout). The books, Coming up and the duplicates refresh behind it, once per session. It asks the sync layer for the cards and the API for the rest; the lists, counts and search are pure functions (lib/contactsSelect) over what it holds.
 * Used by: the contacts screens and their pane.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { getBooks, getComingUp, getDuplicates, prepareContactFixtures, subscribeContacts } from '@/api/contactsApi';
import type { ComingUp, ContactBook, DuplicateGroup } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import type { Person } from '@/api/types';
import type { KindFilter, SortOrder } from '@/lib/contactsSelect';
import { syncEvents } from '@/sync/engine/events';
import { refreshBook } from '@/sync/dav/contactsOperations';
import { getAnswer, putAnswer } from '@/sync/answerCache';
import { offlineDb } from '@/sync/offlineDb';

/** The key of the books and folders in the device's answers. */
export const BOOKS_ANSWER = 'contacts.books';

/** True once this session has asked the server for the books, Coming up and the duplicates; later visits keep them and only follow the topics. */
let refreshedThisSession = false;

/** Forgets that the session refreshed (sign-out, tests). */
export function resetContactsSession(): void {
  refreshedThisSession = false;
}

function firstView(books: readonly ContactBook[]): ContactsView | null {
  const first = books.find((b) => b.family) ?? books[0];
  return first ? { book: first.id, folder: first.folders[0]?.id ?? '' } : null;
}

/** What the list shows: a folder of a book (`folder` empty for "Not filed"), or nothing chosen yet. */
export interface ContactsView {
  book: string;
  folder: string;
}

interface ContactsState {
  books: ContactBook[];
  cards: Card[];
  loaded: boolean;
  failed: boolean;
  /** Counts the tries of a failed load: ContactsLayout starts the sync again when it changes. */
  attempt: number;
  view: ContactsView | null;
  filter: KindFilter;
  query: string;
  sort: SortOrder;
  selectedId: string | null;
  comingUp: ComingUp[];
  duplicates: DuplicateGroup[];

  /** Loads the books and cards (the device's copy first), syncs them, and follows the topics until the returned function runs. */
  start: (people: readonly Person[]) => () => void;
  /** Tries a failed load again. */
  retry: () => void;
  /** Shows a folder; a search that was on ends. */
  setView: (view: ContactsView) => void;
  setFilter: (filter: KindFilter) => void;
  setQuery: (query: string) => void;
  setSort: (sort: SortOrder) => void;
  select: (id: string | null) => void;
  /** Reloads the duplicate groups (after a merge, a dismissal, or a change of cards). */
  loadDuplicates: () => Promise<void>;
}

async function readCards(): Promise<Card[]> {
  return offlineDb.cards.toArray();
}

export const useContactsStore = create<ContactsState>()(
  devtools(
    (set, get) => ({
      books: [],
      cards: [],
      loaded: false,
      failed: false,
      attempt: 0,
      view: null,
      filter: 'all',
      query: '',
      sort: 'name',
      selectedId: null,
      comingUp: [],
      duplicates: [],

      start: (people) => {
        let stopped = false;
        const stops: Array<() => void> = [];
        const reload = async () => {
          const cards = await readCards();
          if (!stopped) set({ cards }, false, 'cards');
        };
        const run = async () => {
          await prepareContactFixtures(people);
          // The device's copy shows at once, and the screen counts as loaded; the server's changes follow behind it.
          const [, keptBooks] = await Promise.all([reload(), getAnswer<ContactBook[]>(BOOKS_ANSWER)]);
          if (stopped) return;
          if (get().books.length === 0 && keptBooks && keptBooks.body.length > 0) {
            set({ books: keptBooks.body, view: get().view ?? firstView(keptBooks.body), loaded: true, failed: false }, false, 'keptBooks');
          } else if (get().cards.length > 0) {
            set({ loaded: true, failed: false }, false, 'device');
          }
          try {
            const books = refreshedThisSession && get().books.length > 0 ? get().books : await getBooks();
            if (stopped) return;
            void putAnswer(BOOKS_ANSWER, books);
            set({ books, view: get().view ?? firstView(books), failed: false }, false, 'books');
            await Promise.all(books.map((b) => refreshBook(b.id).catch(() => 0)));
            if (stopped) return;
            if (!get().loaded) set({ loaded: true }, false, 'synced');
            for (const book of books) stops.push(subscribeContacts(book.id, () => void refreshBook(book.id).catch(() => 0)));
            if (refreshedThisSession) return;
            refreshedThisSession = true;
            const [comingUp] = await Promise.all([getComingUp(6).catch(() => []), get().loadDuplicates()]);
            if (!stopped) set({ comingUp }, false, 'comingUp');
          } catch {
            // Offline: what the device holds is what the lists show.
            if (!stopped) set({ loaded: get().loaded || get().cards.length > 0, failed: !get().loaded && get().cards.length === 0 }, false, 'failed');
          }
        };
        stops.push(
          syncEvents.subscribe((event) => {
            if (event.type === 'books-changed') void reload().then(() => get().loadDuplicates());
          }),
        );
        void run();
        return () => {
          stopped = true;
          for (const stop of stops) stop();
        };
      },

      retry: () => set((s) => ({ failed: false, attempt: s.attempt + 1 }), false, 'retry'),

      // Choosing a folder ends a search: the list shows that folder, not the matches.
      setView: (view) => set({ view, selectedId: null, query: '' }, false, 'view'),
      setFilter: (filter) => set({ filter }, false, 'filter'),
      setQuery: (query) => set({ query }, false, 'query'),
      setSort: (sort) => set({ sort }, false, 'sort'),
      select: (selectedId) => set({ selectedId }, false, 'select'),

      loadDuplicates: async () => {
        try {
          const duplicates = await getDuplicates();
          set({ duplicates }, false, 'duplicates');
        } catch {
          // Duplicates are a convenience; the list simply stays as it was.
        }
      },
    }),
    { name: 'ContactsStore' },
  ),
);
