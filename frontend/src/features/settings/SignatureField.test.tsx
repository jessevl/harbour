/**
 * @file SignatureField.test.tsx
 * @description The signature field around its rich editor (stubbed here; the editor is exercised in the browser): it opens the account's HTML, saves what the editor hands over when it loses focus and only when the HTML changed, shows the letter count and the `-- ` preview, says in words when saving failed, and is the same field for the Home mailbox, which either adult edits.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailAccount } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { SignatureField } from './SignatureField';

const api = vi.hoisted(() => ({ saveSignature: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: () => null }));
vi.mock('@/ui/rich/SignatureEditor', () => ({
  SignatureEditor: ({ initialHtml, label, onCommit, onCount }: { initialHtml: string; label: string; onCommit: (html: string, text: string) => void; onCount?: (n: number) => void }) => (
    <div>
      <div role="textbox" aria-label={label} data-initial={initialHtml} />
      <button type="button" onClick={() => onCount?.(12)}>count</button>
      <button type="button" onClick={() => onCommit('<p>Cheers,</p><p>Jelle</p>', 'Cheers,\nJelle')}>commit new</button>
      <button type="button" onClick={() => onCommit(initialHtml, 'Jelle')}>commit same</button>
    </div>
  ),
}));

const account = (over: Partial<MailAccount> = {}): MailAccount => ({ id: 'a1', address: 'jelle@harbour.test', name: 'Jelle', owner: 'u1', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over });

beforeEach(() => {
  vi.clearAllMocks();
  useMailAccountsStore.setState({ accounts: [account()] });
  api.saveSignature.mockImplementation((id: string, signatureHtml: string) => Promise.resolve(account({ id, signatureHtml, signature: 'Cheers,\nJelle' })));
});

describe('SignatureField', () => {
  it('opens the saved HTML, saves what the editor hands over, and shows the preview', async () => {
    render(<SignatureField account={account({ signatureHtml: '<p>Jelle</p>', signature: 'Jelle' })} />);
    expect(await screen.findByRole('textbox', { name: 'Signature of jelle@harbour.test' })).toHaveAttribute('data-initial', '<p>Jelle</p>');
    fireEvent.click(screen.getByText('commit new'));
    await waitFor(() => expect(api.saveSignature).toHaveBeenCalledWith('a1', '<p>Cheers,</p><p>Jelle</p>'));
    expect(screen.getByLabelText('Preview of the signature')).toHaveTextContent('-- Cheers, Jelle');
  });

  it('does not save what did not change', async () => {
    render(<SignatureField account={account({ signatureHtml: '<p>Jelle</p>', signature: 'Jelle' })} />);
    fireEvent.click(await screen.findByText('commit same'));
    expect(api.saveSignature).not.toHaveBeenCalled();
  });

  it('counts the letters as they are written', async () => {
    render(<SignatureField account={account()} />);
    fireEvent.click(await screen.findByText('count'));
    expect(screen.getByText('12 / 2,000')).toBeInTheDocument();
  });

  it('says so when saving failed', async () => {
    api.saveSignature.mockRejectedValue(new Error('offline'));
    render(<SignatureField account={account()} />);
    fireEvent.click(await screen.findByText('commit new'));
    expect(await screen.findByRole('status')).toHaveTextContent('The signature could not be saved');
  });

  it('is the same field for the Home mailbox, whoever of the adults opens it', async () => {
    render(<SignatureField account={account({ id: 'h1', address: 'home@harbour.test', owner: '', home: true })} />);
    expect(await screen.findByRole('textbox', { name: 'Signature of the Home mailbox' })).toBeInTheDocument();
    fireEvent.click(screen.getByText('commit new'));
    await waitFor(() => expect(api.saveSignature).toHaveBeenCalledWith('h1', '<p>Cheers,</p><p>Jelle</p>'));
  });
});
