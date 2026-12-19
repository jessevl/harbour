/**
 * @file AliasesField.test.tsx
 * @description "Addresses you send from": the account's own address first, an added alias is sent to the server with the others, a refused address says so, removing one sends the list without it, a JMAP account lists the provider's own identities, and the field says that the provider must allow an alias.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailAccount } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { AliasesField } from './AliasesField';

const api = vi.hoisted(() => ({ saveAliases: vi.fn(), listIdentities: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: () => null }));

const account = (over: Partial<MailAccount> = {}): MailAccount => ({ id: 'a1', address: 'jelle@harbour.test', name: 'Jelle', owner: 'u1', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over });

beforeEach(() => {
  vi.clearAllMocks();
  useMailAccountsStore.setState({ accounts: [account()] });
  api.listIdentities.mockResolvedValue([]);
  api.saveAliases.mockImplementation((id: string, aliases: unknown[]) => Promise.resolve(account({ id, aliases: aliases as MailAccount['aliases'] })));
});

describe('AliasesField', () => {
  it('adds an alias with its name and says the provider must allow it', async () => {
    render(<AliasesField account={account()} />);
    expect(screen.getByText('jelle@harbour.test')).toBeInTheDocument();
    expect(screen.getByText(/Your provider must allow sending from it/)).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Add an address'), { target: { value: 'shop@example.org' } });
    fireEvent.change(screen.getAllByLabelText('Name that shows')[0] as HTMLElement, { target: { value: 'The shop' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(api.saveAliases).toHaveBeenCalledWith('a1', [{ address: 'shop@example.org', name: 'The shop', signature: '', signatureHtml: '' }]));
  });

  it('does not send what is not an address', () => {
    render(<AliasesField account={account()} />);
    fireEvent.change(screen.getByLabelText('Add an address'), { target: { value: 'shop' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(api.saveAliases).not.toHaveBeenCalled();
    expect(screen.getByRole('status')).toHaveTextContent('whole address');
  });

  it('removes an alias by sending the list without it', async () => {
    const a = account({ aliases: [{ address: 'shop@example.org', name: '', signature: '', signatureHtml: '' }, { address: 'info@example.org', name: '', signature: '', signatureHtml: '' }] });
    render(<AliasesField account={a} />);
    fireEvent.click(screen.getByRole('button', { name: 'Remove shop@example.org' }));
    await waitFor(() => expect(api.saveAliases).toHaveBeenCalledWith('a1', [{ address: 'info@example.org', name: '', signature: '', signatureHtml: '' }]));
  });

  it('lists the identities of a JMAP provider', async () => {
    api.listIdentities.mockResolvedValue([{ address: 'info@harbour.test', name: '', signature: '', signatureHtml: '' }]);
    render(<AliasesField account={account({ protocol: 'jmap' })} />);
    expect(await screen.findByText('info@harbour.test')).toBeInTheDocument();
    expect(screen.getByText('From your provider')).toBeInTheDocument();
  });
});
