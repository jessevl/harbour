/**
 * @file CardDetail.test.tsx
 * @description Writing and calling from an open card: a phone number has Call (a tel link) and an address has Write; Write, a member's mail button and a home's Message all open Harbour's compose with the person or the home chip in To for an adult with a mail account, and a mailto link for a kid. The Delete question names the card on screen, takes the focus to its first button, and Keep gives it back to Delete. With us says when it could not be loaded, with Try again, rather than "Nothing planned". The compose starter and the accounts are stood in for.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ContactBook } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import type { Role } from '@/api/types';

vi.mock('@/sync/dav/contactsOperations', () => ({ queueCardEdit: vi.fn(), queueCardDelete: vi.fn(), queueMoveToFolder: vi.fn() }));
vi.mock('@/api/contactsApi', () => ({ getWithUs: vi.fn(async () => ({ instances: [], mail: [] })) }));
const draft = vi.hoisted(() => ({ startNew: vi.fn(async () => undefined), open: vi.fn() }));
vi.mock('@/lib/useOpenDraft', () => ({ useOpenDraft: () => draft }));
const me = vi.hoisted(() => ({ role: 'adult' as Role }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => ({ id: 'u1', role: me.role }) }));
const accounts = vi.hoisted(() => ({ state: { loaded: true, forbidden: false, accounts: [{ id: 'a1' }], reload: vi.fn(async () => undefined) } }));
vi.mock('@/stores/mailAccountsStore', () => ({ useMailAccountsStore: { getState: () => accounts.state } }));

import { getWithUs } from '@/api/contactsApi';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { CardDetail } from './CardDetail';

registerHarbourIcons();

const base = { book: 'b1', folder: '', href: 'x.vcf', etag: '"e"', version: '4.0', homes: [], updated: '' };
const fatima: Card = { ...base, id: 'p1', uid: 'urn:uuid:u1', kind: 'individual', name: { full: 'Fatima Benali' }, phones: [{ value: '+31 6 12345678' }], emails: [{ value: 'fatima@example.org' }], homes: ['h1'] };
const yara: Card = { ...base, id: 'p3', uid: 'urn:uuid:u3', kind: 'individual', name: { full: 'Yara Benali' } };
const home: Card = { ...base, id: 'h1', uid: 'urn:uuid:uh', kind: 'group', name: { full: 'The Benali home' }, members: [{ card: 'urn:uuid:u1', id: 'p1', role: 'parent' }, { card: 'urn:uuid:u3', id: 'p3', role: 'child' }] };
const book: ContactBook = { id: 'b1', slug: 'family-book', name: 'Family book', family: true, readOnly: false, modseq: 1, ruleEpoch: 1, davPath: '', counts: { people: 2, homes: 1, unfiled: 0 }, folders: [] };

const homeChip = { name: 'The Benali home', address: '', card: '', home: 'urn:uuid:uh', members: [{ name: 'Fatima Benali', address: 'fatima@example.org', role: 'parent' }] };
const fatimaChip = { name: 'Fatima Benali', address: 'fatima@example.org', card: 'urn:uuid:u1', home: '', members: [] };

function open(card: Card) {
  render(<CardDetail card={card} allCards={[fatima, yara, home]} books={[book]} people={[]} today="2026-11-09" readOnly={false} onOpen={() => undefined} onGone={() => undefined} />);
}

let href = '';
beforeEach(() => {
  vi.clearAllMocks();
  me.role = 'adult';
  accounts.state.accounts = [{ id: 'a1' }];
  href = '';
  // Only the href a mailto link sets is read: the rest of Location is not needed here.
  const location = { get href() { return href; }, set href(value: string) { href = value; } };
  vi.spyOn(window, 'location', 'get').mockReturnValue(location as unknown as Location);
});
afterEach(() => vi.restoreAllMocks());

describe('Call and Write on a card', () => {
  it('puts Call beside a number and Write beside an address', () => {
    open(fatima);
    expect(screen.getByRole('link', { name: 'Call +31 6 12345678' })).toHaveAttribute('href', 'tel:+31612345678');
    expect(screen.getByRole('button', { name: 'Write to fatima@example.org' })).toHaveTextContent('Write');
  });

  it('writes in Harbour for an adult with a mail account', async () => {
    open(fatima);
    fireEvent.click(screen.getByRole('button', { name: 'Write to fatima@example.org' }));
    await waitFor(() => expect(draft.startNew).toHaveBeenCalledWith(undefined, [fatimaChip]));
    expect(href).toBe('');
  });

  it('writes to a home as one home chip with Message all, and to a member from their row', async () => {
    open(home);
    fireEvent.click(screen.getByRole('button', { name: 'Message all' }));
    await waitFor(() => expect(draft.startNew).toHaveBeenCalledWith(undefined, [homeChip]));
    fireEvent.click(screen.getByRole('button', { name: 'Write to Fatima Benali' }));
    await waitFor(() => expect(draft.startNew).toHaveBeenLastCalledWith(undefined, [fatimaChip]));
    expect(screen.queryByRole('button', { name: 'Write to Yara Benali' })).toBeNull();
  });

  it('opens a mailto link for a kid, and for an adult without a mail account', async () => {
    me.role = 'kid';
    open(home);
    fireEvent.click(screen.getByRole('button', { name: 'Message all' }));
    await waitFor(() => expect(href).toBe('mailto:fatima@example.org'));
    expect(draft.startNew).not.toHaveBeenCalled();
    me.role = 'adult';
    accounts.state.accounts = [];
    href = '';
    fireEvent.click(screen.getByRole('button', { name: 'Message all' }));
    await waitFor(() => expect(href).toBe('mailto:fatima@example.org'));
    expect(draft.startNew).not.toHaveBeenCalled();
  });
});

describe('the Delete question', () => {
  it('names the card, takes the focus to its first button and gives it back on Keep', async () => {
    open(fatima);
    const ask = screen.getByRole('button', { name: 'Delete Fatima Benali' });
    act(() => ask.focus());
    fireEvent.click(ask);
    const question = screen.getByRole('group', { name: 'Delete Fatima Benali?' });
    expect(question).toHaveTextContent('Delete Fatima Benali?');
    expect(screen.getByRole('button', { name: 'Delete card' })).toHaveFocus();
    fireEvent.click(screen.getByRole('button', { name: 'Keep' }));
    expect(screen.getByRole('button', { name: 'Delete Fatima Benali' })).toHaveFocus();
  });
});

describe('With us', () => {
  it('says it could not be loaded, with Try again, instead of "Nothing planned"', async () => {
    vi.mocked(getWithUs).mockRejectedValueOnce(new Error('offline'));
    open(fatima);
    expect(await screen.findByText('What is planned with them could not be loaded.')).toBeInTheDocument();
    expect(screen.queryByText(/Nothing planned/)).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Nothing planned with them in the next 60 days.')).toBeInTheDocument();
    expect(getWithUs).toHaveBeenCalledTimes(2);
  });
});
