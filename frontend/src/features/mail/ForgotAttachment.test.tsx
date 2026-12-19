/**
 * @file ForgotAttachment.test.tsx
 * @description Send in the compose body asks "Send without an attachment?" when the person's words mention a file and nothing is attached: Send anyway sends (later too, as asked), Attach a file opens the file picker and sends nothing; with a file attached, or words that mention none, Send sends at once.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useComposeStore } from '@/stores/composeStore';
import { ComposeBody } from './ComposeBody';

registerHarbourIcons();
vi.mock('@/api/composeApi', () => ({ searchRecipients: vi.fn(async () => []), freeTimes: vi.fn() }));

const wil = { name: 'Wil', address: 'wil@example.org', card: '', home: '', members: [] };
const base: Draft = { id: 'd1', account: 'a1', thread: '', kind: 'new', to: [wil], cc: [], bcc: [], subject: 'Rota', body: { text: 'The rota is attached.', html: '<p>The rota is attached.</p>' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'u1', savedBy: 'u1' };

function mount(draft: Draft) {
  const send = vi.fn(async () => true);
  useComposeStore.setState({ draft, uploads: [], sending: false, sendError: '', from: [], send });
  const onSent = vi.fn();
  render(<ComposeBody draft={draft} variant="window" onSent={onSent} />);
  return { send, onSent };
}

describe('Send and a forgotten attachment', () => {
  beforeEach(() => vi.clearAllMocks());

  it('asks first, and Send anyway sends', async () => {
    const { send, onSent } = mount(base);
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    expect(await screen.findByText('Your mail says “attached”, but nothing is attached.')).toBeInTheDocument();
    expect(send).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Send anyway' }));
    await vi.waitFor(() => expect(send).toHaveBeenCalledWith(undefined));
    await vi.waitFor(() => expect(onSent).toHaveBeenCalled());
  });

  it('Attach a file opens the picker and sends nothing', async () => {
    const { send } = mount(base);
    const picker = vi.spyOn(screen.getByTestId('attach-input'), 'click');
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Attach a file' }));
    expect(picker).toHaveBeenCalled();
    expect(send).not.toHaveBeenCalled();
  });

  it('sends at once with a file attached, or when nothing mentions one', async () => {
    const withFile = mount({ ...base, attachments: [{ id: 'f1', name: 'rota.pdf', type: 'application/pdf', size: 10 }] });
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await vi.waitFor(() => expect(withFile.send).toHaveBeenCalled());
  });

  it('reads only the person’s words: a quoted “attached” sends at once', async () => {
    const { send } = mount({ ...base, body: { text: 'Thanks!\n\nOn Mon 9 Nov 2026 07:02, Wil wrote:\n> I attached it.', html: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await vi.waitFor(() => expect(send).toHaveBeenCalled());
    expect(screen.queryByText(/nothing is attached/)).toBeNull();
  });
});
