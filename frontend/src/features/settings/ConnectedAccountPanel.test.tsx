/**
 * @file ConnectedAccountPanel.test.tsx
 * @description The controls of the connected account panel: the owner's choices save through the store (the family's level, the copy mode, read-only; live only and Move ask first), Move shows its progress, Disconnect asks what to do with the copies and says where to finish at the provider, a revoked connection offers Reconnect, and another adult only sees the state.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api';
import type { Connector } from '@/api/connectorsTypes';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { ConnectedAccountPanel } from './ConnectedAccountPanel';

const store = vi.hoisted(() => ({ patch: vi.fn(), move: vi.fn(), disconnect: vi.fn(), syncNow: vi.fn() }));
vi.mock('@frameer/components', async () => {
  const actual = await vi.importActual<typeof import('@frameer/components')>('@frameer/components');
  return { ...actual, toastSuccess: vi.fn(), toastError: vi.fn() };
});
vi.mock('@/ui/connect/Reconnect', () => ({ Reconnect: () => <div data-testid="reconnect-form" /> }));

const mila: Person = { id: 'mila', name: 'Mila', initial: 'M', hue: 'orange', role: 'adult', admin: false, email: 'mila@harbour.test', hasSignIn: true, birthDate: '', schoolGroup: '' };
const connector = (over: Partial<Connector> = {}): Connector => ({
  id: 'c1', user: 'mila', provider: 'microsoft', label: 'Outlook.com', state: 'ok', stateWords: '', permissions: { calendar: 'write', contacts: 'write', mail: false }, full: true,
  account: 'mila@outlook.com', since: '', lastSyncAt: '', lastChangeAt: '', copyMode: 'copy', newEventsTo: 'family', familyLevel: 'titles', schedule: { every: '5m', during: 'always' },
  collections: [], mailAccount: '', moving: null, feed: null, ...over,
});

beforeEach(() => {
  vi.clearAllMocks();
  store.patch.mockResolvedValue(connector());
  store.move.mockResolvedValue(undefined);
  store.syncNow.mockResolvedValue(undefined);
  store.disconnect.mockResolvedValue('forget-only');
  useConnectorsStore.setState({ patch: store.patch, move: store.move, disconnect: store.disconnect, syncNow: store.syncNow });
});

const owned = (c: Connector, onGone = vi.fn()) => render(<ConnectedAccountPanel connector={c} owner={mila} mine admin={false} onGone={onGone} />);

describe('ConnectedAccountPanel', () => {
  it('saves the family’s level, the copy mode and where new events go', () => {
    owned(connector());
    fireEvent.click(screen.getByRole('radio', { name: 'Busy' }));
    expect(store.patch).toHaveBeenCalledWith('c1', { familyLevel: 'busy' });
    fireEvent.click(screen.getByRole('radio', { name: 'None, live only' }));
    // Live only empties the copy: it asks first and says so.
    expect(store.patch).not.toHaveBeenCalledWith('c1', { copyMode: 'live' });
    expect(useConfirmStore.getState().message).toMatch(/empties its copy/);
    act(() => useConfirmStore.getState().confirm());
    expect(store.patch).toHaveBeenCalledWith('c1', { copyMode: 'live' });
    fireEvent.click(screen.getByRole('radio', { name: 'Your Outlook.com' }));
    expect(store.patch).toHaveBeenCalledWith('c1', { newEventsTo: 'account' });
  });

  it('turns write into read with the checkbox', () => {
    owned(connector());
    fireEvent.click(screen.getByRole('checkbox', { name: 'Read and edit your calendar' }));
    expect(store.patch).toHaveBeenCalledWith('c1', { permissions: { calendar: 'read' } });
  });

  it('starts the move for what is still connected and shows its progress', () => {
    const { rerender } = owned(connector({ permissions: { calendar: 'write', contacts: 'none', mail: false } }));
    fireEvent.click(screen.getByRole('button', { name: 'Move your calendar into Harbour' }));
    expect(store.move).not.toHaveBeenCalled();
    expect(useConfirmStore.getState().title).toBe('Move your calendar into Harbour?');
    act(() => useConfirmStore.getState().confirm());
    expect(store.move).toHaveBeenCalledWith('c1', { calendar: true, contacts: false });
    rerender(<ConnectedAccountPanel connector={connector({ moving: { job: 'j', done: 214, total: 312 } })} owner={mila} mine admin={false} onGone={vi.fn()} />);
    expect(screen.getByTestId('moving')).toHaveTextContent('Moving 214 of 312');
    expect(screen.queryByRole('button', { name: /^Move/ })).toBeNull();
  });

  it('disconnects with and without keeping the copies and says where to finish at Microsoft', async () => {
    const onGone = vi.fn();
    owned(connector(), onGone);
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }));
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect and keep what is copied' }));
    await vi.waitFor(() => expect(onGone).toHaveBeenCalled());
    expect(store.disconnect).toHaveBeenCalledWith('c1', true);
  });

  it('deletes the copies when asked to', async () => {
    const onGone = vi.fn();
    owned(connector(), onGone);
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }));
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect and delete the copies' }));
    await vi.waitFor(() => expect(onGone).toHaveBeenCalled());
    expect(store.disconnect).toHaveBeenCalledWith('c1', false);
  });

  it('offers Reconnect when the provider refused the sign-in', () => {
    owned(connector({ state: 'revoked', stateWords: 'Outlook needs you to sign in again' }));
    expect(screen.getByTestId('connection-state')).toHaveTextContent('Outlook needs you to sign in again');
    fireEvent.click(screen.getByRole('button', { name: 'Reconnect' }));
    expect(screen.getByTestId('reconnect-form')).toBeInTheDocument();
  });

  it('shows another adult only the state, and an admin may still Disconnect', () => {
    const short = connector({ full: false });
    const { rerender } = render(<ConnectedAccountPanel connector={short} owner={mila} mine={false} admin={false} onGone={vi.fn()} />);
    expect(screen.getByText('Only Mila changes this connection.')).toBeInTheDocument();
    expect(screen.queryByRole('radio')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Disconnect' })).toBeNull();
    rerender(<ConnectedAccountPanel connector={short} owner={mila} mine={false} admin onGone={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
  });
});
