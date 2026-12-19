/**
 * @file senderCard.test.ts
 * @description The sender card's lookup: an unknown address offers the writable books, a known one says its book and home, answers are kept for a minute, and adding a contact sends the name split and forgets the answer.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { addSender, bookLabel, forgetSender, lookUpSender } from './senderCard';

const api = vi.hoisted(() => ({
  searchRecipients: vi.fn(),
  getBooks: vi.fn(),
  getCard: vi.fn(),
  createCard: vi.fn(() => Promise.resolve({})),
}));
vi.mock('@/api/composeApi', () => ({ searchRecipients: api.searchRecipients }));
vi.mock('@/api/contactsApi', () => ({ getBooks: api.getBooks, getCard: api.getCard, createCard: api.createCard }));

const books = [
  { id: 'fam', family: true, readOnly: false },
  { id: 'mine', family: false, readOnly: false },
  { id: 'ro', family: false, readOnly: true },
];

beforeEach(() => {
  forgetSender();
  vi.clearAllMocks();
  api.getBooks.mockResolvedValue(books);
});

describe('lookUpSender', () => {
  it('offers the writable books for an address nobody has', async () => {
    api.searchRecipients.mockResolvedValue([{ kind: 'person', name: 'X', address: 'x@y.test', card: '', homes: [], members: [], home: '' }]);
    expect(await lookUpSender('X@y.test')).toEqual({ card: '', book: '', home: '', writable: [{ id: 'fam', label: 'Family book' }, { id: 'mine', label: 'Only mine' }] });
  });
  it('says the book and the home of a known address', async () => {
    api.searchRecipients.mockResolvedValue([{ kind: 'person', name: 'Wil', address: 'wil@x.test', card: 'c1', homes: ['The de Vries home'], members: [], home: '' }]);
    api.getCard.mockResolvedValue({ id: 'c1', book: 'fam' });
    expect(await lookUpSender('wil@x.test')).toMatchObject({ card: 'c1', book: 'Family book', home: 'The de Vries home' });
  });
  it('keeps the answer for a minute', async () => {
    api.searchRecipients.mockResolvedValue([]);
    await lookUpSender('a@x.test', 1000);
    await lookUpSender('A@x.test', 30_000);
    expect(api.searchRecipients).toHaveBeenCalledTimes(1);
    await lookUpSender('a@x.test', 70_000);
    expect(api.searchRecipients).toHaveBeenCalledTimes(2);
  });
});

describe('addSender', () => {
  it('splits the name, sends the address and forgets the answer', async () => {
    api.searchRecipients.mockResolvedValue([]);
    await lookUpSender('z@x.test');
    await addSender('mine', 'Zoe van Dijk', 'z@x.test');
    expect(api.createCard).toHaveBeenCalledWith('mine', undefined, { kind: 'individual', name: { full: 'Zoe van Dijk', given: 'Zoe', family: 'van Dijk' }, emails: [{ value: 'z@x.test' }] });
    await lookUpSender('z@x.test');
    expect(api.searchRecipients).toHaveBeenCalledTimes(2);
  });
  it('uses the part before the @ when the mail gave no name', async () => {
    await addSender('mine', 'z@x.test', 'z@x.test');
    expect(api.createCard).toHaveBeenCalledWith('mine', undefined, expect.objectContaining({ name: { full: 'z', given: 'z' } }));
  });
  it('words the books', () => {
    expect(bookLabel({ family: true })).toBe('Family book');
    expect(bookLabel({ family: false })).toBe('Only mine');
  });
});
