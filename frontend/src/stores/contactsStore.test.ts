/**
 * @file contactsStore.test.ts
 * @description The contacts store loads from the device first: with cards on the device the screen is loaded before the server has answered anything, the books kept from the last visit give the folders at once, a device that holds nothing is loaded only once the server's cards are in, a failure with nothing held is `failed` until Try again, and the books, Coming up and duplicates are asked for once per session.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ContactBook } from '@/api/contactsTypes';
import { putAnswer } from '@/sync/answerCache';
import { offlineDb, type OfflineCard } from '@/sync/offlineDb';

const api = vi.hoisted(() => ({
  getBooks: vi.fn(),
  getComingUp: vi.fn(),
  getDuplicates: vi.fn(),
}));

vi.mock('@/api/contactsApi', () => ({
  ...api,
  prepareContactFixtures: async () => undefined,
  subscribeContacts: () => () => undefined,
}));
const sync = vi.hoisted(() => ({ refreshBook: vi.fn(async () => 0) }));
vi.mock('@/sync/dav/contactsOperations', () => sync);

import { BOOKS_ANSWER, resetContactsSession, useContactsStore } from './contactsStore';

const book: ContactBook = { id: 'b1', name: 'Family', family: true, readOnly: false, folders: [{ id: 'f1', name: 'Homes' }] } as unknown as ContactBook;
const card = { id: 'c1', book: 'b1', folder: 'f1', sortName: 'a' } as unknown as OfflineCard;
const never = () => new Promise<never>(() => undefined);

beforeEach(async () => {
  await Promise.all([offlineDb.cards.clear(), offlineDb.answers.clear()]);
  resetContactsSession();
  useContactsStore.setState({ books: [], cards: [], loaded: false, failed: false, attempt: 0, view: null });
  sync.refreshBook.mockReset().mockResolvedValue(0);
  api.getBooks.mockReset();
  api.getComingUp.mockReset().mockResolvedValue([]);
  api.getDuplicates.mockReset().mockResolvedValue([]);
});

describe('contactsStore.start', () => {
  it('is loaded after the device read, while the server has not answered', async () => {
    await offlineDb.cards.put(card);
    api.getBooks.mockImplementation(never);
    const stop = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(useContactsStore.getState().loaded).toBe(true));
    expect(useContactsStore.getState().cards).toHaveLength(1);
    stop();
  });

  it('shows the kept books and their first folder at once', async () => {
    await putAnswer(BOOKS_ANSWER, [book]);
    api.getBooks.mockImplementation(never);
    const stop = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(useContactsStore.getState().loaded).toBe(true));
    expect(useContactsStore.getState().books).toHaveLength(1);
    expect(useContactsStore.getState().view).toEqual({ book: 'b1', folder: 'f1' });
    stop();
  });

  it('holds nothing: loaded only once the server’s cards are in, so the list never says empty while they come', async () => {
    api.getBooks.mockResolvedValue([book]);
    let release: (n: number) => void = () => undefined;
    sync.refreshBook.mockImplementation(() => new Promise<number>((resolve) => (release = resolve)));
    const stop = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(useContactsStore.getState().books).toHaveLength(1));
    expect(useContactsStore.getState().loaded).toBe(false);
    release(0);
    await vi.waitFor(() => expect(useContactsStore.getState().loaded).toBe(true));
    stop();
  });

  it('is failed when the server cannot be reached and the device holds nothing; retry tries again', async () => {
    api.getBooks.mockRejectedValue(new Error('offline'));
    const stop = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(useContactsStore.getState().failed).toBe(true));
    expect(useContactsStore.getState().loaded).toBe(false);
    useContactsStore.getState().retry();
    expect(useContactsStore.getState()).toMatchObject({ failed: false, attempt: 1 });
    stop();
  });

  it('asks the server for the books, Coming up and duplicates once per session', async () => {
    api.getBooks.mockResolvedValue([book]);
    const first = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(api.getDuplicates).toHaveBeenCalledTimes(1));
    first();
    const second = useContactsStore.getState().start([]);
    await vi.waitFor(() => expect(useContactsStore.getState().loaded).toBe(true));
    await new Promise((resolve) => setTimeout(resolve, 30));
    second();
    expect(api.getBooks).toHaveBeenCalledTimes(1);
    expect(api.getDuplicates).toHaveBeenCalledTimes(1);
    expect(api.getComingUp).toHaveBeenCalledTimes(1);
  });

  it('ends a search when a folder is chosen', () => {
    useContactsStore.setState({ query: 'wil', selectedId: 'c1' });
    useContactsStore.getState().setView({ book: 'b1', folder: 'f1' });
    expect(useContactsStore.getState().query).toBe('');
    expect(useContactsStore.getState().selectedId).toBeNull();
  });
});
