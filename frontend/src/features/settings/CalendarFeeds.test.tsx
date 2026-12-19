/**
 * @file CalendarFeeds.test.tsx
 * @description Settings › Calendars: Personal, the work feeds and the calendars from links as rows with their state on the right, one open at a time, and From a link opening the subscribe dialog; a kid sees no Add. The subscribe dialog sends the link, name, Me or Family, hue and interval as a feed that is not a work calendar (and offers the Family to adults only), FeedCard shows the state and Remove asks first, and calendarFeedsOf lists the person's own feeds and the family's.
 * Used by: the test run.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api';
import type { Connector } from '@/api/connectorsTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { calendarFeedsOf, workFeedsOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { SubscribeDialog } from '@/ui/SubscribeDialog';
import { CalendarsSettings } from './CalendarsSettings';
import { FeedCard } from './FeedCard';

const mocks = vi.hoisted(() => ({ role: 'adult', addFeed: vi.fn(), disconnect: vi.fn(), syncNow: vi.fn() }));
registerHarbourIcons();
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => false }));
vi.mock('@frameer/components', async () => {
  const actual = await vi.importActual<typeof import('@frameer/components')>('@frameer/components');
  return {
    ...actual,
    toastSuccess: vi.fn(),
    toastError: vi.fn(),
    Modal: ({ title, children }: { title: string; children: React.ReactNode }) => <div role="dialog" aria-label={title}>{children}</div>,
  };
});
vi.mock('@/stores/mePerson', () => ({
  useMePerson: (): Person => ({ id: 'jelle', name: 'Jelle', initial: 'J', hue: 'blue', role: mocks.role as Person['role'], admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }),
}));

const connector = (over: Partial<Connector> = {}): Connector => ({
  id: 'f1', user: 'jelle', provider: 'ics', label: 'Club', state: 'ok', stateWords: '', permissions: { calendar: 'read', contacts: 'none', mail: false }, full: true,
  account: 'club.example', since: '', lastSyncAt: '', lastChangeAt: '', copyMode: 'copy', newEventsTo: 'family', familyLevel: 'titles', schedule: { every: '1h', during: 'always' },
  collections: [], mailAccount: '', moving: null, feedFor: 'me',
  feed: { display: 'club.example/matches.ics', every: '1h', during: 'always', suggestedEvery: null, lastCheckedAt: '', lastChangedAt: '', details: 'all', lastStatus: 200, for: 'me', work: false },
  ...over,
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.role = 'adult';
  mocks.addFeed.mockResolvedValue('f1');
  mocks.disconnect.mockResolvedValue('forget-only');
  mocks.syncNow.mockResolvedValue(undefined);
  useConnectorsStore.setState({ addFeed: mocks.addFeed, disconnect: mocks.disconnect, syncNow: mocks.syncNow });
});

describe('SubscribeDialog', () => {
  it('adds a feed that is not a work calendar', async () => {
    const onClose = vi.fn();
    render(<SubscribeDialog onClose={onClose} />);
    expect(screen.getByRole('button', { name: 'Add the calendar' })).toBeDisabled();
    fireEvent.change(screen.getByLabelText('Calendar link'), { target: { value: ' webcal://club.example/matches.ics ' } });
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Club' } });
    fireEvent.click(screen.getByRole('radio', { name: 'Family' }));
    fireEvent.click(screen.getByRole('radio', { name: 'red' }));
    fireEvent.click(screen.getByRole('radio', { name: '15 min' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add the calendar' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(mocks.addFeed).toHaveBeenCalledWith({ url: 'webcal://club.example/matches.ics', name: 'Club', for: 'family', work: false, hue: 'red', schedule: { every: '15m', during: 'always' } });
  });

  it('offers the Family to adults only and shows what the server refuses', async () => {
    mocks.role = 'kid';
    mocks.addFeed.mockRejectedValue(new Error('no'));
    render(<SubscribeDialog onClose={vi.fn()} />);
    expect(screen.queryByRole('radio', { name: 'Family' })).toBeNull();
    fireEvent.change(screen.getByLabelText('Calendar link'), { target: { value: 'https://x.example/a.ics' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add the calendar' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
});

describe('CalendarsSettings', () => {
  const work = connector({ id: 'w', label: 'Work', feed: { ...(connector().feed as NonNullable<Connector['feed']>), work: true } });
  beforeEach(() => useConnectorsStore.setState({ connectors: [connector(), work], loaded: true, failed: false, forbidden: false, start: () => () => undefined }));

  it('lists Personal, the work feed and the calendar from a link, one open at a time', () => {
    render(<CalendarsSettings />);
    expect(screen.getByTestId('work-feed-row')).toHaveTextContent('Up to date');
    expect(screen.getByTestId('calendar-feed-row')).toHaveTextContent('From a link · yours');
    fireEvent.click(screen.getByRole('button', { name: /^Club/ }));
    expect(screen.getByTestId('feed-link')).toHaveTextContent('club.example/matches.ics');
    fireEvent.click(screen.getByRole('button', { name: /^Personal/ }));
    expect(screen.queryByTestId('feed-link')).toBeNull();
    expect(screen.getByRole('link', { name: /Who sees it/ })).toHaveAttribute('href', '/settings/sharing');
  });

  it('opens the subscribe dialog from From a link', () => {
    render(<CalendarsSettings />);
    fireEvent.click(screen.getByRole('button', { name: /^From a link/ }));
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('offers a kid nothing to add', () => {
    useConnectorsStore.setState({ forbidden: true, connectors: [] });
    render(<CalendarsSettings />);
    expect(screen.queryByRole('region', { name: 'Add' })).toBeNull();
  });
});

describe('FeedCard', () => {
  it('shows the state, checks now and asks before it removes', async () => {
    const onGone = vi.fn();
    render(<FeedCard connector={connector()} onGone={onGone} removeWords="The calendar itself is not changed." testId="calendar-feed" />);
    expect(screen.getByTestId('feed-link')).toHaveTextContent('club.example/matches.ics');
    fireEvent.click(screen.getByRole('button', { name: /Check now/ }));
    expect(mocks.syncNow).toHaveBeenCalledWith('f1');
    fireEvent.click(screen.getByRole('button', { name: 'Remove this feed' }));
    expect(mocks.disconnect).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(onGone).toHaveBeenCalled());
    expect(mocks.disconnect).toHaveBeenCalledWith('f1', false);
  });
});

describe('calendarFeedsOf', () => {
  const list = [
    connector(),
    connector({ id: 'w', feed: { ...(connector().feed as NonNullable<Connector['feed']>), work: true } }),
    connector({ id: 'fam', user: 'mila', full: false, feed: null, feedFor: 'family' }),
    connector({ id: 'theirs', user: 'mila', full: false, feed: null, feedFor: 'me' }),
  ];
  it('lists the person’s own feeds and the family’s, and keeps work feeds apart', () => {
    expect(calendarFeedsOf(list, 'jelle').map((c) => c.id)).toEqual(['f1', 'fam']);
    expect(workFeedsOf(list, 'jelle').map((c) => c.id)).toEqual(['w']);
  });
});
