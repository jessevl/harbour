/**
 * @file PasswordSignIn.test.tsx
 * @description Connecting iCloud asks "Also add my iCloud mail", ticked to begin with: the sign-in carries `mail: true` while it is ticked and `mail: false` once it is not; another CalDAV server is not asked and keeps the purpose it was given.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Purpose } from '@/api/connectorsTypes';
import { PasswordSignIn } from './PasswordSignIn';

const api = vi.hoisted(() => ({ connectWithPassword: vi.fn(() => Promise.resolve({ connector: {}, error: '' })) }));
vi.mock('@/api/connectorsApi', () => api);

const purpose: Purpose = { calendar: true, contacts: 'keep', mail: true, returnTo: '/onboarding' };

function fill() {
  fireEvent.change(screen.getByLabelText('Email address'), { target: { value: 'mila@icloud.com' } });
  fireEvent.change(screen.getByLabelText('App-specific password'), { target: { value: 'abcd-efgh-ijkl-mnop' } });
}

beforeEach(() => api.connectWithPassword.mockClear());

describe('iCloud sign-in', () => {
  it('asks to add the iCloud mail too, ticked to begin with', async () => {
    render(<PasswordSignIn provider="icloud" purpose={purpose} email="" server="" carried="" onDone={vi.fn()} />);
    expect(screen.getByRole('checkbox', { name: 'Also add my iCloud mail' })).toBeChecked();
    fill();
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(api.connectWithPassword).toHaveBeenCalledWith('icloud', expect.anything(), expect.objectContaining({ calendar: true, mail: true })));
  });

  it('makes no mail account when it is unticked', async () => {
    render(<PasswordSignIn provider="icloud" purpose={purpose} email="" server="" carried="" onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole('checkbox', { name: 'Also add my iCloud mail' }));
    fill();
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(api.connectWithPassword).toHaveBeenCalledWith('icloud', expect.anything(), expect.objectContaining({ calendar: true, mail: false })));
  });

  it('does not ask for another CalDAV server', () => {
    render(<PasswordSignIn provider="caldav" purpose={purpose} email="mila@fastmail.example" server="" carried="" onDone={vi.fn()} />);
    expect(screen.queryByRole('checkbox')).toBeNull();
  });
});
