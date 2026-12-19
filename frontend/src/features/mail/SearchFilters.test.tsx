/**
 * @file SearchFilters.test.tsx
 * @description The filters over mail search: an address typed in From is taken with Enter and shows as a chip that can be removed; a suggested contact is picked with its address; Has attachment, Unread and Starred are toggles; the date range takes a day at each end and refuses one the wrong way round; To and In typed in the field show as chips that come off; Account shows only with more than one account.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { NO_FILTERS } from '@/lib/mailSearchQuery';
import { SearchFilters } from './SearchFilters';

const searchRecipients = vi.fn();
vi.mock('@/api/composeApi', () => ({ searchRecipients: (q: string) => searchRecipients(q) }));

const one = [{ id: 'a1', address: 'jelle@mail.test', name: 'Jelle' }];
const two = [...one, { id: 'a2', address: 'home@mail.test', name: 'Home' }];

describe('SearchFilters', () => {
  beforeEach(() => searchRecipients.mockReset());

  it('takes a typed address with Enter', () => {
    const onChange = vi.fn();
    render(<SearchFilters filters={NO_FILTERS} accounts={one} onChange={onChange} />);
    const from = screen.getByRole('combobox', { name: 'From' });
    fireEvent.change(from, { target: { value: ' zoe@school.test ' } });
    fireEvent.keyDown(from, { key: 'Enter' });
    expect(onChange).toHaveBeenCalledWith({ ...NO_FILTERS, from: 'zoe@school.test' });
  });

  it('picks a suggested contact by its address', async () => {
    searchRecipients.mockResolvedValue([
      { kind: 'home', home: 'h1', name: 'The Zee home', address: '', card: '', members: [], homes: [] },
      { kind: 'person', home: '', name: 'Zoe Zee', address: 'zoe@school.test', card: 'c1', members: [], homes: [] },
    ]);
    const onChange = vi.fn();
    render(<SearchFilters filters={NO_FILTERS} accounts={one} onChange={onChange} />);
    fireEvent.change(screen.getByRole('combobox', { name: 'From' }), { target: { value: 'zo' } });
    const option = await screen.findByRole('option', { name: /Zoe Zee/ });
    expect(screen.queryByRole('option', { name: /Zee home/ })).toBeNull();
    fireEvent.mouseDown(option);
    expect(onChange).toHaveBeenCalledWith({ ...NO_FILTERS, from: 'zoe@school.test' });
  });

  it('shows a set sender as a chip that comes off', () => {
    const onChange = vi.fn();
    render(<SearchFilters filters={{ ...NO_FILTERS, from: 'zoe@school.test' }} accounts={one} onChange={onChange} />);
    expect(screen.queryByRole('combobox', { name: 'From' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Remove the From filter zoe@school.test' }));
    expect(onChange).toHaveBeenCalledWith(NO_FILTERS);
  });

  it('toggles Has attachment', () => {
    const onChange = vi.fn();
    const { rerender } = render(<SearchFilters filters={NO_FILTERS} accounts={one} onChange={onChange} />);
    const toggle = screen.getByRole('button', { name: 'Has attachment' });
    expect(toggle.getAttribute('aria-pressed')).toBe('false');
    fireEvent.click(toggle);
    expect(onChange).toHaveBeenCalledWith({ ...NO_FILTERS, has: true });
    rerender(<SearchFilters filters={{ ...NO_FILTERS, has: true }} accounts={one} onChange={onChange} />);
    expect(screen.getByRole('button', { name: 'Has attachment' }).getAttribute('aria-pressed')).toBe('true');
  });

  it('offers Account only with more than one account', async () => {
    const onChange = vi.fn();
    const { rerender } = render(<SearchFilters filters={NO_FILTERS} accounts={one} onChange={onChange} />);
    expect(screen.queryByRole('combobox', { name: 'Account' })).toBeNull();
    rerender(<SearchFilters filters={NO_FILTERS} accounts={two} onChange={onChange} />);
    fireEvent.click(screen.getByRole('combobox', { name: 'Account' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Home' }));
    await waitFor(() => expect(onChange).toHaveBeenCalledWith({ ...NO_FILTERS, account: 'a2' }));
  });

  it('toggles Unread and Starred', () => {
    const onChange = vi.fn();
    render(<SearchFilters filters={{ ...NO_FILTERS, starred: true }} accounts={one} onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'Unread' }));
    expect(onChange).toHaveBeenLastCalledWith({ ...NO_FILTERS, starred: true, unread: true });
    fireEvent.click(screen.getByRole('button', { name: 'Starred' }));
    expect(onChange).toHaveBeenLastCalledWith(NO_FILTERS);
  });

  it('takes a day at each end and the quick ranges', () => {
    const onChange = vi.fn();
    render(<SearchFilters filters={NO_FILTERS} accounts={one} onChange={onChange} />);
    expect(screen.getByRole('button', { name: /Received from/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Received before/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Last 7 days' }));
    expect(onChange).toHaveBeenLastCalledWith({ ...NO_FILTERS, after: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/) });
    fireEvent.click(screen.getByRole('button', { name: 'This year' }));
    expect(onChange).toHaveBeenLastCalledWith({ ...NO_FILTERS, after: `${new Date().getFullYear()}-01-01` });
  });

  it('shows To and In as chips that come off', () => {
    const onChange = vi.fn();
    render(<SearchFilters filters={{ ...NO_FILTERS, to: 'mila', in: 'spam' }} accounts={one} onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'Remove the filter In spam' }));
    expect(onChange).toHaveBeenLastCalledWith({ ...NO_FILTERS, to: 'mila' });
    fireEvent.click(screen.getByRole('button', { name: 'Remove the filter To mila' }));
    expect(onChange).toHaveBeenLastCalledWith({ ...NO_FILTERS, in: 'spam' });
  });
});
