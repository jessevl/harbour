/**
 * @file ContactPicker.test.tsx
 * @description Choosing a contact of the Family book to hold care: the people of the book are listed with their address or the words that Harbour will not mail them, a search narrows them, the ones already offered are left out, and a pick hands back the card's care id, name and address.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Card } from '@/api/davTypes';
import { ContactPicker } from './ContactPicker';

const api = vi.hoisted(() => ({ getFamilyCards: vi.fn() }));
vi.mock('@/api/contactsApi', () => api);

const card = (id: string, uid: string, name: string, emails: string[] = [], kind: Card['kind'] = 'individual'): Card => ({ id, book: 'b', folder: '', href: `${id}.vcf`, uid, etag: '', version: '4.0', homes: [], updated: '', kind, name: { full: name }, emails: emails.map((value) => ({ value })) });

beforeEach(() => {
  vi.clearAllMocks();
  api.getFamilyCards.mockResolvedValue([
    card('1', 'urn:uuid:AAAA-1', 'Oma Rie', ['oma@verbeek.example']),
    card('2', 'urn:uuid:BBBB-2', 'Eva Smit'),
    card('3', 'urn:uuid:CCCC-3', 'The de Vries home', [], 'group'),
    card('4', 'urn:uuid:DDDD-4', 'Opa Hans', ['hans@verbeek.example']),
  ]);
});

describe('ContactPicker', () => {
  it('lists the people of the Family book with their address or the words that they are not mailed', async () => {
    render(<ContactPicker onPick={vi.fn()} onClose={vi.fn()} />);
    expect(await screen.findByRole('button', { name: /Oma Rie/ })).toHaveTextContent('oma@verbeek.example');
    expect(screen.getByRole('button', { name: /Eva Smit/ })).toHaveTextContent('Harbour will not mail them');
    expect(screen.queryByText(/de Vries home/)).not.toBeInTheDocument(); // a home is no person
  });

  it('narrows the list by what is typed and leaves out those already offered', async () => {
    render(<ContactPicker exclude={['dddd-4']} onPick={vi.fn()} onClose={vi.fn()} />);
    await screen.findByRole('button', { name: /Oma Rie/ });
    expect(screen.queryByRole('button', { name: /Opa Hans/ })).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Search the Family book'), { target: { value: 'eva' } });
    expect(screen.queryByRole('button', { name: /Oma Rie/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Eva Smit/ })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Search the Family book'), { target: { value: 'zzz' } });
    expect(screen.getByText(/Nobody in the Family book is called/)).toBeInTheDocument();
  });

  it('hands back the card’s care id, name and address', async () => {
    const onPick = vi.fn();
    render(<ContactPicker onPick={onPick} onClose={vi.fn()} />);
    fireEvent.click(await screen.findByRole('button', { name: /Oma Rie/ }));
    expect(onPick).toHaveBeenCalledWith({ id: 'aaaa-1', name: 'Oma Rie', email: 'oma@verbeek.example' });
  });

  it('says when the book cannot be read, and cancels', async () => {
    api.getFamilyCards.mockRejectedValue(new Error('offline'));
    const onClose = vi.fn();
    render(<ContactPicker onPick={vi.fn()} onClose={onClose} />);
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('could not be read'));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalled();
  });
});
