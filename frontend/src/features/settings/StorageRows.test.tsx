/**
 * @file StorageRows.test.tsx
 * @description Settings › Storage: one row per adult and kid with where their things live on the right ("In Harbour" until they connect an account); a row opens to the calendar, contacts and mail in words (a work feed added, "Family book only" for a kid) and to each connection as a row that opens its panel; the family space is always in Harbour.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api';
import type { Connector } from '@/api/connectorsTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { StorageRows } from './StorageRows';

vi.mock('@/api/mailApi', () => ({ listAccounts: () => Promise.resolve([]) }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => undefined }));
vi.mock('./ConnectedAccountPanel', () => ({
  ConnectedAccountPanel: ({ connector, admin }: { connector: Connector; admin: boolean }) => <section data-testid="connected-account" data-admin={String(admin)} aria-label={connector.label} />,
}));
registerHarbourIcons();

const person = (id: string, over: Partial<Person> = {}): Person => ({ id, name: id, initial: id.charAt(0), hue: 'orange', role: 'adult', admin: false, email: `${id}@harbour.test`, hasSignIn: true, birthDate: '', schoolGroup: '', ...over });
const outlook = { id: 'c1', user: 'Mila', provider: 'microsoft', label: 'Outlook.com', state: 'ok', full: true, permissions: { calendar: 'write', contacts: 'read', mail: false }, account: 'mila@outlook.com' } as unknown as Connector;
const work = { id: 'w1', user: 'Mila', provider: 'ics', label: 'Work', state: 'ok', full: true, feed: { work: true }, permissions: { calendar: 'read', contacts: 'none', mail: false }, account: '' } as unknown as Connector;

beforeEach(() => {
  useConnectorsStore.setState({ connectors: [outlook, work], start: () => () => undefined });
});

describe('StorageRows', () => {
  it('says where each person’s things live, in Harbour until they connect an account', () => {
    render(<StorageRows people={[person('Mila'), person('Jelle', { admin: true }), person('Nina', { role: 'kid' })]} admin />);
    const rows = screen.getAllByRole('button');
    expect(rows.map((r) => r.textContent)).toEqual([expect.stringContaining('Outlook.com'), expect.stringContaining('In Harbour'), expect.stringContaining('In Harbour')]);
    expect(screen.getByText('Adult · admin')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Where everything lives' })).toHaveTextContent('Always in Harbour');
  });

  it('opens a person to the three kinds in words and to their connection’s panel', () => {
    render(<StorageRows people={[person('Mila'), person('Nina', { role: 'kid' })]} admin />);
    fireEvent.click(screen.getByRole('button', { name: 'Mila' }));
    const mila = screen.getByRole('group', { name: 'Mila' });
    expect(mila).toHaveTextContent('CalendarOutlook.com · Connected, two-way + Work feed');
    expect(mila).toHaveTextContent('ContactsOutlook.com · Connected, read-only');
    expect(mila).toHaveTextContent('MailIn their own account');
    expect(screen.queryByTestId('connected-account')).toBeNull();
    fireEvent.click(within(mila).getByRole('button', { name: 'Mila · Outlook.com' }));
    expect(screen.getByTestId('connected-account')).toHaveAttribute('data-admin', 'true');

    fireEvent.click(screen.getByRole('button', { name: 'Nina' }));
    const nina = screen.getByRole('group', { name: 'Nina' });
    expect(nina).toHaveTextContent('ContactsFamily book only');
    expect(nina).toHaveTextContent('MailNone');
  });
});
