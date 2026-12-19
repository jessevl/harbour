/**
 * @file questions.test.tsx
 * @description Settings that cannot be undone ask first and say what happens: Revoke a device (Other devices), and Remove of a client ID (how many connections go to Reconnect). Nothing is sent until the question is answered.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { Connector } from '@/api/connectorsTypes';
import type { Device } from '@/api/devicesTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useAuthStore } from '@/stores/authStore';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useDevicesStore } from '@/stores/devicesStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { ClientIdsForm } from './ClientIdsForm';
import { DevicesSettings } from './DevicesSettings';

vi.mock('./DriftAddress', () => ({ DriftAddress: () => null }));
registerHarbourIcons();

const jelle: Person = { id: 'j', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'j@harbour.test', hasSignIn: true, birthDate: '', schoolGroup: '' };
const phone: Device = { id: 'd1', name: 'Jelle’s iPhone', platform: 'ios', books: 'all', created: '', lastSeenAt: '', lastClient: '' as never, revokedAt: '', companion: '' };

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ me: { id: 'j', email: 'j@harbour.test', name: 'Jelle', initial: 'J' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [jelle] } as never });
});

describe('questions before what cannot be undone', () => {
  it('asks before a device is revoked', async () => {
    const revoke = vi.fn(() => Promise.resolve());
    useDevicesStore.setState({ devices: [phone], loaded: true, error: null, created: null, load: vi.fn(() => Promise.resolve()), forget: vi.fn(), revoke } as never);
    render(<DevicesSettings />);
    fireEvent.click(screen.getByRole('button', { name: /^Jelle’s iPhone/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Revoke Jelle’s iPhone' }));
    expect(revoke).not.toHaveBeenCalled();
    expect(useConfirmStore.getState()).toMatchObject({ isOpen: true, title: 'Revoke Jelle’s iPhone?' });
    expect(useConfirmStore.getState().message).toMatch(/stops syncing calendars and contacts at once/);
    act(() => useConfirmStore.getState().confirm());
    expect(revoke).toHaveBeenCalledWith('d1');
  });

  it('asks before a client ID is removed and says which connections it cuts', () => {
    const saveApps = vi.fn(() => Promise.resolve());
    const outlook = { id: 'c1', provider: 'microsoft' } as Connector;
    useConnectorsStore.setState({ apps: { returnUrl: '', microsoft: { clientId: 'abc', set: true }, google: { clientId: '', set: false } }, connectors: [outlook, { ...outlook, id: 'c2' }], saveApps });
    render(<ClientIdsForm admin />);
    fireEvent.click(screen.getByRole('button', { name: /^Microsoft/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(saveApps).not.toHaveBeenCalled();
    expect(useConfirmStore.getState().title).toBe('Remove the Microsoft client ID?');
    expect(useConfirmStore.getState().message).toBe('All 2 of the household’s Microsoft connections stop syncing and need Reconnect once a client ID is saved again.');
    act(() => useConfirmStore.getState().confirm());
    expect(saveApps).toHaveBeenCalledWith({ microsoft: null });
  });
});
