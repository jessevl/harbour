/**
 * @file PasswordConnect.test.tsx
 * @description The Connect card of iCloud in Settings: "Also add my iCloud mail" is ticked to begin with and goes with the sign-in as `mail`; unticked it asks for no mail account. The card for another server starts with mail off. A field the server refuses is marked with what to type, and Apple's refusal is said as Harbour wrote it.
 */
import { ClientResponseError } from 'pocketbase';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { PasswordConnect } from './PasswordConnect';

const signIn = vi.fn(() => Promise.resolve({ connector: { label: 'iCloud' }, error: '' }));

beforeEach(() => {
  signIn.mockClear();
  useConnectorsStore.setState({ signIn } as never);
});

describe('connecting iCloud in Settings', () => {
  it('starts with the iCloud mail ticked and sends it', async () => {
    render(<PasswordConnect provider="icloud" bare />);
    const box = screen.getByRole('checkbox', { name: /Also add my iCloud mail/ });
    expect(box).toBeChecked();
    fireEvent.change(screen.getByLabelText('Apple Account email'), { target: { value: 'mila@icloud.com' } });
    fireEvent.change(screen.getByLabelText('App-specific password'), { target: { value: 'abcd-efgh-ijkl-mnop' } });
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    await waitFor(() => expect(signIn).toHaveBeenCalledWith('icloud', expect.anything(), expect.objectContaining({ mail: true })));
  });

  it('asks for no mail account once it is unticked', async () => {
    render(<PasswordConnect provider="icloud" bare />);
    fireEvent.click(screen.getByRole('checkbox', { name: /Also add my iCloud mail/ }));
    fireEvent.change(screen.getByLabelText('Apple Account email'), { target: { value: 'mila@icloud.com' } });
    fireEvent.change(screen.getByLabelText('App-specific password'), { target: { value: 'abcd-efgh-ijkl-mnop' } });
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    await waitFor(() => expect(signIn).toHaveBeenCalledWith('icloud', expect.anything(), expect.objectContaining({ mail: false })));
  });
});

describe('a refused sign-in', () => {
  const refuse = (status: number, message: string, data: Record<string, unknown> = {}) => new ClientResponseError({ url: '/api/connect/icloud', status, response: { status, message, data } });
  const fill = () => {
    fireEvent.change(screen.getByLabelText('Apple Account email'), { target: { value: 'mila@icloud.com' } });
    fireEvent.change(screen.getByLabelText('App-specific password'), { target: { value: 'my apple id password' } });
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
  };

  it('marks the app-specific password with what it looks like', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    signIn.mockRejectedValueOnce(refuse(400, 'Invalid value.', { appPassword: { code: 'validation_invalid_value', message: 'Invalid value.' } }));
    render(<PasswordConnect provider="icloud" bare />);
    fill();
    const field = screen.getByLabelText('App-specific password');
    await waitFor(() => expect(field).toHaveAttribute('aria-invalid', 'true'));
    await waitFor(() => expect(field).toHaveFocus());
    expect(screen.getByText(/four groups of four letters/)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('says Apple’s refusal as the server wrote it', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    signIn.mockRejectedValueOnce(refuse(422, 'Apple did not accept this app-specific password.'));
    render(<PasswordConnect provider="icloud" bare />);
    fill();
    expect(await screen.findByRole('alert')).toHaveTextContent('Apple did not accept this app-specific password.');
    expect(screen.getByLabelText('App-specific password')).not.toHaveAttribute('aria-invalid');
  });
});
