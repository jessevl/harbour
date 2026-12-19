/**
 * @file savedSearchStore.ts
 * @description The person's saved searches, pinned under Pinned in the mail pane: read from the server once per person (they are kept per person on the server, so every device shows the same), pinned from the search results with "Save this search", and unpinned from the pane. A kid or a helper (403) has none.
 * Used by: the section pane (whether Pinned shows), features/mail/PinnedSearches and SearchResults.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { deleteSavedSearch, listSavedSearches, saveSearch, type SavedSearch } from '@/api/mailSavedApi';

interface SavedSearchState {
  /** The person whose searches these are; empty until loaded. */
  person: string;
  searches: SavedSearch[];
  /** Reads the person's searches, once per person (`force` reads them again). */
  load: (person: string, force?: boolean) => Promise<void>;
  /** Pins a search; resolves with the pin, or null when it could not be saved. */
  save: (query: string, account: string) => Promise<SavedSearch | null>;
  /** Unpins a search; resolves false when it could not be. */
  remove: (id: string) => Promise<boolean>;
}

export const useSavedSearchStore = create<SavedSearchState>()(
  devtools(
    (set, get) => ({
      person: '',
      searches: [],
      load: async (person, force = false) => {
        if (!person || (!force && get().person === person)) return;
        set({ person, ...(get().person === person ? {} : { searches: [] }) }, false, 'load');
        try {
          const searches = await listSavedSearches();
          if (get().person === person) set({ searches }, false, 'loaded');
        } catch {
          // Mail is not for this person, or the server is away: no pins until the next load.
        }
      },
      save: async (query, account) => {
        try {
          const saved = await saveSearch({ query, account });
          set((s) => ({ searches: s.searches.some((x) => x.id === saved.id) ? s.searches : [...s.searches, saved] }), false, 'saved');
          return saved;
        } catch {
          return null;
        }
      },
      remove: async (id) => {
        const before = get().searches;
        set({ searches: before.filter((s) => s.id !== id) }, false, 'removed');
        try {
          await deleteSavedSearch(id);
          return true;
        } catch {
          set({ searches: before }, false, 'remove/failed');
          return false;
        }
      },
    }),
    { name: 'savedSearchStore' },
  ),
);
