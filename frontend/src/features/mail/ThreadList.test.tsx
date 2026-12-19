/**
 * @file ThreadList.test.tsx
 * @description A list that could not be loaded says so with Try again and is asked for again every minute while it stays failed, as its words promise; the kids' text names no number of adults and no other section; the Inbox's one Updates row and the Updates view's way back.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { UpdatesSummary } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';
import { ThreadList } from './ThreadList';

vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn(), useRouter: () => ({ history: { push: vi.fn() } }) }));
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn(() => () => undefined) }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

const view = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;
const updatesView = { kind: 'box', box: 'inbox', chip: 'updates' } as const;
const updates = { count: 12, unread: 3, threads: [{ who: 'PostNL' }, { who: 'Bol.com' }, { who: 'PostNL' }].map((t, i) => ({ ...t, id: `u${i}` })) } as unknown as UpdatesSummary;
const refresh = vi.fn(() => Promise.resolve());

beforeEach(() => {
  vi.useFakeTimers();
  refresh.mockClear();
  useMailStore.setState({ rows: [], updates: null, loaded: true, failed: true, forbidden: false, next: '', loadingMore: false, refresh });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('ThreadList', () => {
  it('offers Try again when the list could not be loaded, and tries again every minute by itself', () => {
    const { unmount } = render(<ThreadList view={view} openId={null} phone={false} />);
    expect(screen.getByTestId('list-failed')).toHaveTextContent('Your mail could not be loaded. It tries again in a minute.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(refresh).toHaveBeenCalledTimes(1);
    act(() => void vi.advanceTimersByTime(60_000));
    expect(refresh).toHaveBeenCalledTimes(2);
    act(() => void vi.advanceTimersByTime(60_000));
    expect(refresh).toHaveBeenCalledTimes(3);
    unmount();
    act(() => void vi.advanceTimersByTime(120_000));
    expect(refresh).toHaveBeenCalledTimes(3);
  });

  it('on a phone names the box at the start of the list’s band, and not on a desktop', () => {
    const { unmount } = render(<ThreadList view={view} openId={null} phone />);
    expect(screen.getByTestId('phone-box')).toHaveTextContent('Inbox');
    unmount();
    render(<ThreadList view={view} openId={null} phone={false} />);
    expect(screen.queryByTestId('phone-box')).toBeNull();
  });

  it('has no density button over the rows: the density is set in Settings › Mail list only', () => {
    render(<ThreadList view={view} openId={null} phone={false} />);
    expect(screen.queryByRole('button', { name: /compact|density/i })).not.toBeInTheDocument();
    expect(screen.queryByTestId('density-toggle')).toBeNull();
  });

  it('leads the Inbox with one Updates row that links to Updates, quiet, with the new count and the senders once each', () => {
    useMailStore.setState({ failed: false, updates });
    const { unmount } = render(<ThreadList view={view} openId={null} phone={false} />);
    const row = screen.getByTestId('updates-row');
    expect(row).toHaveAttribute('href', '/mail/updates');
    // Its name is its words, as they read: what it is, who wrote, how many are new.
    expect(row).toHaveAccessibleName('Updates PostNL, Bol.com 3 new');
    expect(screen.getByTestId('updates-new')).toHaveTextContent('3 new');
    expect(screen.queryByRole('group', { name: 'Show in the Inbox' })).toBeNull();
    unmount();
    // Not on the compose screen's Inbox, not under Updates itself, and not when nothing is under Updates.
    const compose = render(<ThreadList view={view} openId={null} phone={false} tools={false} />);
    expect(screen.queryByTestId('updates-row')).toBeNull();
    compose.unmount();
    const own = render(<ThreadList view={updatesView} openId={null} phone={false} />);
    expect(screen.queryByTestId('updates-row')).toBeNull();
    own.unmount();
    useMailStore.setState({ updates: null });
    render(<ThreadList view={view} openId={null} phone={false} />);
    expect(screen.queryByTestId('updates-row')).toBeNull();
  });

  it('heads Updates with a way back to the Inbox, on a phone in place of the box', () => {
    useMailStore.setState({ failed: false });
    render(<ThreadList view={updatesView} openId={null} phone />);
    expect(screen.getByRole('link', { name: 'Back to the Inbox' })).toHaveAttribute('href', '/mail/inbox');
    expect(screen.getByRole('heading', { name: 'Updates' })).toBeInTheDocument();
    expect(screen.queryByTestId('phone-box')).toBeNull();
    expect(screen.getByTestId('thread-list')).toHaveAccessibleName('Updates');
  });

  it('stops trying once the list has loaded', () => {
    render(<ThreadList view={view} openId={null} phone={false} />);
    act(() => useMailStore.setState({ failed: false }));
    act(() => void vi.advanceTimersByTime(180_000));
    expect(refresh).not.toHaveBeenCalled();
    expect(screen.queryByTestId('list-failed')).toBeNull();
  });

  it('tells a kid that mail is for the adults, and nothing more', () => {
    useMailStore.setState({ forbidden: true });
    render(<ThreadList view={view} openId={null} phone={false} />);
    expect(screen.getByText('Mail is for the adults of the household.')).toBeInTheDocument();
  });
});
