/**
 * @file SaveSearchButton.test.tsx
 * @description Save this search pins the search on screen as the text that makes it, with its account, and then offers Unpin; a failure says so; a search for nothing offers nothing. The pinned search shows in the pane under Pinned (PinnedSearches), opens the search, and unpins from there.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { NO_FILTERS } from '@/lib/mailSearchQuery';
import { useSavedSearchStore } from '@/stores/savedSearchStore';
import { PinnedSearches } from './PinnedSearches';
import { SaveSearchButton } from './SaveSearchButton';

const api = vi.hoisted(() => ({ saveSearch: vi.fn(), deleteSavedSearch: vi.fn(), listSavedSearches: vi.fn() }));
vi.mock('@/api/mailSavedApi', () => api);
const toast = vi.hoisted(() => ({ toastError: vi.fn() }));
vi.mock('@frameer/components', () => ({ ChromeIcon: () => null, toastError: toast.toastError }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => null }));
const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate, useLocation: () => ({ pathname: '/mail/search', search: { q: 'trip', is: 'unread' } }) }));

beforeEach(() => {
  vi.clearAllMocks();
  useSavedSearchStore.setState({ person: 'u1', searches: [] });
});

describe('SaveSearchButton', () => {
  it('pins the search as typed text with its account, then offers Unpin', async () => {
    api.saveSearch.mockResolvedValue({ id: 's1', name: 'trip is:unread', query: 'trip is:unread', account: 'a1' });
    render(<SaveSearchButton q="trip" filters={{ ...NO_FILTERS, unread: true, account: 'a1' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save this search' }));
    await waitFor(() => expect(api.saveSearch).toHaveBeenCalledWith({ query: 'trip is:unread', account: 'a1' }));
    expect(await screen.findByRole('button', { name: 'Unpin this search' })).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Pinned in the mail pane as “trip is:unread”.');
    api.deleteSavedSearch.mockResolvedValue(undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Unpin this search' }));
    await waitFor(() => expect(api.deleteSavedSearch).toHaveBeenCalledWith('s1'));
    expect(await screen.findByRole('button', { name: 'Save this search' })).toBeInTheDocument();
  });

  it('says so when the search could not be saved', async () => {
    api.saveSearch.mockRejectedValue(new Error('offline'));
    render(<SaveSearchButton q="trip" filters={NO_FILTERS} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save this search' }));
    await waitFor(() => expect(toast.toastError).toHaveBeenCalledWith('That search could not be saved. Try again in a moment.'));
  });

  it('offers nothing for a search for nothing', () => {
    render(<SaveSearchButton q=" " filters={NO_FILTERS} />);
    expect(screen.queryByRole('button')).toBeNull();
  });
});

describe('PinnedSearches', () => {
  it('lists the pins, marks the one on screen, opens one and unpins one', async () => {
    useSavedSearchStore.setState({ searches: [{ id: 's1', name: 'Unread trips', query: 'trip is:unread', account: '' }, { id: 's2', name: 'From Zoe', query: 'from:zoe@x.test', account: 'a1' }] });
    render(<PinnedSearches />);
    const current = screen.getByRole('link', { name: 'Unread trips' });
    expect(current).toHaveAttribute('aria-current', 'page');
    const other = screen.getByRole('link', { name: 'From Zoe' });
    expect(other).not.toHaveAttribute('aria-current');
    expect(other.getAttribute('href')).toBe('/mail/search?q=&from=zoe%40x.test&account=a1');
    fireEvent.click(other);
    expect(navigate).toHaveBeenCalledWith({ to: '/mail/search', search: { q: '', from: 'zoe@x.test', account: 'a1' } });
    api.deleteSavedSearch.mockResolvedValue(undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Unpin the search From Zoe' }));
    await waitFor(() => expect(screen.queryByRole('link', { name: 'From Zoe' })).toBeNull());
    expect(api.deleteSavedSearch).toHaveBeenCalledWith('s2');
  });
});
