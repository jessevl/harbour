/**
 * @file MailAccountsSettings.test.tsx
 * @description Settings › Mail accounts without a server: the accounts are rows with their state in words that open to Check now, Remove (asked in place first), the signature and the addresses, Add an account finds the settings of an address and shows them, a refused password says which step failed and why and saves nothing, and a good password adds the account.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailAccount } from '@/api/mailTypes';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { MailAccountsSettings } from './MailAccountsSettings';

const api = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  discover: vi.fn(),
  createAccount: vi.fn(),
  deleteAccount: vi.fn(),
  syncAccount: vi.fn(),
  saveSignature: vi.fn(),
  listFolders: vi.fn(),
  signInFailure: vi.fn(),
  subscribeMail: vi.fn(() => () => undefined),
}));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: (error: unknown) => (typeof error === 'object' && error !== null && 'status' in error && typeof error.status === 'number' ? error.status : null) }));
vi.mock('@frameer/components', async () => {
  const actual = await vi.importActual<typeof import('@frameer/components')>('@frameer/components');
  return { ...actual, toastSuccess: vi.fn(), toastError: vi.fn() };
});

const account = (over: Partial<MailAccount> = {}): MailAccount => ({ id: 'a1', address: 'jelle@harbour.test', name: 'Jelle', owner: 'u1', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '2026-11-09T07:00:00Z', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over });

beforeEach(() => {
  vi.clearAllMocks();
  api.listAccounts.mockResolvedValue([account(), account({ id: 'a2', address: 'home@harbour.test', name: 'Home', owner: '', home: true, state: 'indexing', progress: { done: 4200, total: 18311 } })]);
  api.signInFailure.mockReturnValue(null);
  useMailAccountsStore.setState({ accounts: [], loaded: false, failed: false, forbidden: false, folders: {}, picked: '' });
  useAuthStore.setState({ phase: 'ready', me: { id: 'u1', email: 'jelle@harbour.test', name: 'Jelle', initial: 'J' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [{ id: 'u1', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'jelle@harbour.test', hasSignIn: true, birthDate: '', schoolGroup: '' }] } });
});

describe('Settings › Mail accounts', () => {
  it('lists the accounts with their state in words', async () => {
    render(<MailAccountsSettings />);
    const list = await screen.findByRole('region', { name: 'Mail accounts' });
    await waitFor(() => expect(within(list).getAllByTestId('mail-account')).toHaveLength(2));
    expect(list).toHaveTextContent('Up to date');
    expect(list).toHaveTextContent('Home mailbox');
    expect(list).toHaveTextContent('Indexing 4,200 of 18,311');
  });

  it('opens an account to check it now and to remove it after asking in place', async () => {
    api.syncAccount.mockResolvedValue(undefined);
    api.deleteAccount.mockResolvedValue(undefined);
    render(<MailAccountsSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'jelle@harbour.test' }));
    expect(screen.getByRole('button', { name: /^Signature/ })).toHaveTextContent('None');
    expect(screen.getByRole('button', { name: /^Addresses you send from/ })).toHaveTextContent('Only this one');
    fireEvent.click(screen.getByRole('button', { name: 'Check now, jelle@harbour.test' }));
    await waitFor(() => expect(api.syncAccount).toHaveBeenCalledWith('a1'));
    fireEvent.click(screen.getByRole('button', { name: 'Remove jelle@harbour.test' }));
    const ask = screen.getByRole('group', { name: 'Remove jelle@harbour.test' });
    expect(api.deleteAccount).not.toHaveBeenCalled();
    fireEvent.click(within(ask).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(api.deleteAccount).toHaveBeenCalledWith('a1', 'jelle@harbour.test'));
  });

  it('finds the settings, says why a sign-in failed, then adds the account', async () => {
    api.discover.mockResolvedValue({ address: 'mila@harbour.test', protocol: 'imap', source: 'provider', imap: { host: 'imap.harbour.test', port: 993, security: 'tls' }, smtp: null, jmapUrl: '', username: 'mila@harbour.test', provider: '', note: '' });
    render(<MailAccountsSettings />);
    await screen.findByRole('region', { name: 'Mail accounts' });
    fireEvent.click(screen.getByRole('button', { name: 'Add an account' }));
    const form = screen.getByRole('form', { name: 'Add a mail account' });
    fireEvent.change(within(form).getByLabelText('Email address'), { target: { value: 'mila@harbour.test' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Find the settings' }));
    expect(await within(form).findByTestId('found-settings')).toHaveTextContent('imap.harbour.test (IMAP)');

    const failure = { step: 'imap', reason: 'auth', detail: '' };
    api.signInFailure.mockReturnValue(failure);
    api.createAccount.mockRejectedValueOnce(new Error('422'));
    fireEvent.change(within(form).getByLabelText('Password'), { target: { value: 'wrong' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Add account' }));
    expect(await within(form).findByTestId('account-problem')).toHaveTextContent('refused the sign-in for reading mail (IMAP)');
    expect(within(form).getByLabelText('Password')).toHaveValue('');

    api.createAccount.mockResolvedValue(account({ id: 'a3', address: 'mila@harbour.test', name: 'mila' }));
    fireEvent.change(within(form).getByLabelText('Password'), { target: { value: 'right' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Add account' }));
    await waitFor(() => expect(api.createAccount).toHaveBeenLastCalledWith({ address: 'mila@harbour.test', name: 'mila', password: 'right', home: false }));
    await waitFor(() => expect(screen.queryByRole('form', { name: 'Add a mail account' })).not.toBeInTheDocument());
  });

  it('asks for the server details only when nothing answered for the domain', async () => {
    const notFound = Object.assign(new Error('404'), { status: 404 });
    api.discover.mockRejectedValue(notFound);
    render(<MailAccountsSettings />);
    await screen.findByRole('region', { name: 'Mail accounts' });
    fireEvent.click(screen.getByRole('button', { name: 'Add an account' }));
    const form = screen.getByRole('form', { name: 'Add a mail account' });
    fireEvent.change(within(form).getByLabelText('Email address'), { target: { value: 'me@nowhere.example' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Find the settings' }));
    expect(await within(form).findByText(/Nothing answered for that domain/)).toBeInTheDocument();
    expect(within(form).getByLabelText('IMAP server')).toBeInTheDocument();
    expect(within(form).getByLabelText('SMTP server')).toBeInTheDocument();
  });
});
