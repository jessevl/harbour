/**
 * @file UnsubscribeLine.test.tsx
 * @description The three forms of leaving a list: a one-click list asks first and calls nothing until Yes, then says "Unsubscribed" and offers Archive; a web link opens in a new tab and calls nothing; a mailto asks, then opens the draft the server made.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { UnsubscribeLine } from './UnsubscribeLine';

const api = vi.hoisted(() => ({ unsubscribe: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());
const toast = vi.hoisted(() => vi.fn());
const archive = vi.hoisted(() => vi.fn());
vi.mock('@/api/mailApi', () => api);
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
vi.mock('@frameer/components', () => ({ toastError: toast }));
vi.mock('@/stores/mailStore', () => ({ useMailStore: { getState: () => ({ detail: { thread: { id: 't1' } }, archive }) } }));

beforeEach(() => vi.clearAllMocks());

describe('UnsubscribeLine', () => {
  it('asks before it calls a one-click list, then offers Archive', async () => {
    api.unsubscribe.mockResolvedValue({ done: true });
    render(<UnsubscribeLine message="m1" sender="De Krant" offer={{ oneClick: true, http: 'https://x.test/u', mailto: '' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    expect(screen.getByText('Unsubscribe from De Krant’s list?')).toBeInTheDocument();
    expect(api.unsubscribe).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    expect(await screen.findByText('Unsubscribed')).toBeInTheDocument();
    expect(api.unsubscribe).toHaveBeenCalledWith('m1');
    fireEvent.click(screen.getByRole('button', { name: 'Archive' }));
    expect(archive).toHaveBeenCalledWith('t1');
  });

  it('calls nothing when the person cancels', () => {
    render(<UnsubscribeLine message="m1" sender="De Krant" offer={{ oneClick: true, http: 'https://x.test/u', mailto: '' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(api.unsubscribe).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Unsubscribe' })).toBeInTheDocument();
  });

  it('says so when the list refuses', async () => {
    api.unsubscribe.mockRejectedValue(new Error('502'));
    render(<UnsubscribeLine message="m1" sender="De Krant" offer={{ oneClick: true, http: 'https://x.test/u', mailto: '' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    await waitFor(() => expect(toast).toHaveBeenCalled());
    expect(screen.queryByText('Unsubscribed')).not.toBeInTheDocument();
  });

  it('opens a web link in a new tab without calling the server', () => {
    render(<UnsubscribeLine message="m1" sender="De Krant" offer={{ oneClick: false, http: 'https://x.test/u', mailto: 'mailto:a@x.test' }} />);
    const link = screen.getByRole('link', { name: /Unsubscribe on De Krant/ });
    expect(link).toHaveAttribute('href', 'https://x.test/u');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(api.unsubscribe).not.toHaveBeenCalled();
  });

  it('asks, then opens the draft a mailto link became', async () => {
    api.unsubscribe.mockResolvedValue({ draft: 'd9' });
    render(<UnsubscribeLine message="m1" sender="De Krant" offer={{ oneClick: false, http: '', mailto: 'mailto:a@x.test' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }));
    expect(api.unsubscribe).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Write the mail' }));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/mail/compose/$draftId', params: { draftId: 'd9' } }));
  });
});
