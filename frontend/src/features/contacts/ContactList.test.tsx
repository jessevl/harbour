/**
 * @file ContactList.test.tsx
 * @description The contact list tells its empty states apart: placeholder bars while the book loads, a failed load with Try again, a search without matches, a filter that hides every row of the folder, and a folder with nothing in it yet.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Card } from '@/api/davTypes';

vi.mock('@/sync/dav/contactsOperations', () => ({ queueCardDelete: vi.fn(), queueMoveToFolder: vi.fn() }));
vi.mock('@/lib/useOpenDraft', () => ({ useOpenDraft: () => ({ startNew: vi.fn(), open: vi.fn() }) }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => ({ id: 'u1', role: 'adult' }) }));

import { registerHarbourIcons } from '@/icons/harbourIcons';
import { ContactList, type ContactListProps } from './ContactList';

registerHarbourIcons();

const fatima: Card = { book: 'b1', folder: '', href: 'x.vcf', etag: '"e"', version: '4.0', homes: [], updated: '', id: 'p1', uid: 'urn:uuid:u1', kind: 'individual', name: { full: 'Fatima Benali' } };

function list(props: Partial<ContactListProps>) {
  const all: ContactListProps = { cards: [], listed: [], allCards: [], people: [], filter: 'all', selectedId: null, onFilter: () => undefined, onOpen: () => undefined, books: [], onGone: () => undefined, title: 'Family book', loaded: true, failed: false, onRetry: () => undefined, searching: false, ...props };
  render(<ContactList {...all} />);
}

describe('the contact list when it shows no rows', () => {
  it('is loading until the book is read, never "Nothing here yet"', () => {
    list({ loaded: false });
    expect(screen.getByRole('status', { name: 'Loading the address book' })).toBeInTheDocument();
    expect(screen.queryByText('Nothing here yet')).not.toBeInTheDocument();
  });

  it('says a failed load with Try again', () => {
    const onRetry = vi.fn();
    list({ loaded: false, failed: true, onRetry });
    expect(screen.getByText('The address book could not be loaded.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('says a search found nothing', () => {
    list({ searching: true });
    expect(screen.getByText('No matches')).toBeInTheDocument();
  });

  it('says the filter hides the folder’s rows', () => {
    list({ listed: [fatima], filter: 'homes' });
    expect(screen.getByText('No homes here')).toBeInTheDocument();
    expect(screen.getByText('All shows the one card of this folder.')).toBeInTheDocument();
  });

  it('says an empty folder is empty', () => {
    list({});
    expect(screen.getByText('Nothing here yet')).toBeInTheDocument();
  });

  it('shows the rows it has while the server is still answering', () => {
    list({ loaded: false, cards: [fatima], listed: [fatima] });
    expect(screen.getByRole('button', { name: /^Fatima Benali/ })).toBeInTheDocument();
    expect(screen.queryByRole('status', { name: 'Loading the address book' })).not.toBeInTheDocument();
  });
});
