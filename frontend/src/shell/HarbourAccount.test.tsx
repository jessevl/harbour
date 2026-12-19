/**
 * @file HarbourAccount.test.tsx
 * @description The account menu of the rail and the phone: the person's name and e-mail, the theme, Your account and Sign out; under Yard also "Signed in with Yard" and the Yard account link; standalone, neither.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const nav = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => nav }));

import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useSuiteStore } from '@/stores/suiteStore';
import { HarbourAccount } from './HarbourAccount';

const signOut = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ phase: 'ready', me: { id: 'u1', email: 'mila@harbour.test', name: 'Mila', initial: 'M' }, signOut });
  useHouseholdStore.setState({ household: null });
  useSuiteStore.setState({ info: { managed: false, yardUrl: '', clientId: 'harbour', public: false }, infoLoaded: true });
});

describe('HarbourAccount', () => {
  it('opens the standalone menu: who, Your account, Sign out', () => {
    render(<HarbourAccount />);
    fireEvent.click(screen.getByRole('button', { name: 'Account (Mila)' }));
    expect(screen.getByText('mila@harbour.test')).toBeVisible();
    expect(screen.queryByText(/Signed in with Yard/)).toBeNull();
    expect(screen.queryByRole('link', { name: /Yard account/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Your account' }));
    expect(nav).toHaveBeenCalledWith({ to: '/settings/$section', params: { section: 'account' } });
    fireEvent.click(screen.getByRole('button', { name: 'Account (Mila)' }));
    fireEvent.click(screen.getByRole('button', { name: 'Sign out' }));
    expect(signOut).toHaveBeenCalled();
  });

  it('shows the initial the person chose', () => {
    useAuthStore.setState({ phase: 'ready', me: { id: 'u1', email: 'mila@harbour.test', name: 'Mila', initial: 'Z' }, signOut });
    render(<HarbourAccount />);
    expect(screen.getByRole('button', { name: 'Account (Mila)' }).textContent).toContain('Z');
  });

  it('under Yard says so and links to the Yard account', () => {
    useSuiteStore.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'harbour', public: false } });
    render(<HarbourAccount />);
    fireEvent.click(screen.getByRole('button', { name: 'Account (Mila)' }));
    expect(screen.getByText('Signed in with Yard')).toBeVisible();
    expect(screen.getByRole('link', { name: /Yard account/ })).toHaveAttribute('href', 'https://box.local/account');
  });

  it('is a bottom sheet on the phone', () => {
    render(<HarbourAccount sheet />);
    fireEvent.click(screen.getByRole('button', { name: 'Account (Mila)' }));
    expect(screen.getByText('mila@harbour.test')).toBeVisible();
  });
});
