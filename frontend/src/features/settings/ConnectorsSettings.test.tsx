/**
 * @file ConnectorsSettings.test.tsx
 * @description Settings › Connected accounts: your connections as rows with their state on the right, one open at a time; `?connection=<id>` opens that one and the address is cleaned; a kid or helper gets one line.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Connector } from '@/api/connectorsTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { ConnectorsSettings } from './ConnectorsSettings';

vi.mock('@/api/connectorsApi', () => ({ getFlow: vi.fn() }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => ({ id: 'mila', name: 'Mila', role: 'adult', admin: false }) }));
vi.mock('./ClientIdsForm', () => ({ ClientIdsForm: () => null }));
vi.mock('./ConnectedAccountPanel', () => ({ ConnectedAccountPanel: ({ connector }: { connector: Connector }) => <section data-testid="connected-account" aria-label={connector.label} /> }));
registerHarbourIcons();

const connector = (id: string, label: string, over: Partial<Connector> = {}) => ({ id, user: 'mila', provider: 'microsoft', label, state: 'ok', full: true, permissions: { calendar: 'write', contacts: 'write', mail: false }, account: `${id}@example.org`, ...over }) as unknown as Connector;

beforeEach(() => {
  useConnectorsStore.setState({ connectors: [connector('c1', 'Outlook.com'), connector('c2', 'iCloud', { provider: 'icloud', state: 'revoked' } as Partial<Connector>)], loaded: true, failed: false, forbidden: false, start: () => () => undefined });
});
afterEach(() => window.history.replaceState(null, '', '/'));

describe('ConnectorsSettings', () => {
  it('lists the connections with their state and opens one at a time', () => {
    render(<ConnectorsSettings />);
    const rows = screen.getAllByTestId('connection');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('Up to date');
    expect(rows[1]).toHaveTextContent('needs you to sign in again');
    fireEvent.click(within(rows[0] as HTMLElement).getByRole('button', { name: /^Outlook.com/ }));
    expect(screen.getByRole('region', { name: 'Outlook.com' })).toBeInTheDocument();
    fireEvent.click(within(rows[1] as HTMLElement).getByRole('button', { name: /^iCloud/ }));
    expect(screen.getAllByTestId('connected-account')).toHaveLength(1);
    expect(screen.getByRole('region', { name: 'iCloud' })).toBeInTheDocument();
  });

  it('opens the connection named by ?connection and cleans the address', () => {
    window.history.replaceState(null, '', '/settings/connectors?connection=c2');
    render(<ConnectorsSettings />);
    expect(screen.getByRole('region', { name: 'iCloud' })).toBeInTheDocument();
    expect(window.location.search).toBe('');
  });

  it('tells a kid or a helper it is for adults', () => {
    useConnectorsStore.setState({ forbidden: true });
    render(<ConnectorsSettings />);
    expect(screen.getByTestId('connectors-forbidden')).toHaveTextContent('for the household’s adults');
  });
});
