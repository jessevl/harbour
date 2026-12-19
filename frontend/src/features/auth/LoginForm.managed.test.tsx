/**
 * @file LoginForm.managed.test.tsx
 * @description The sign-in page under Yard: Continue with Yard as the primary button, nothing else (no password form, even for the owner), and no invitation text.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const start = vi.hoisted(() => vi.fn());
vi.mock('./yardSignIn', () => ({ startYardSignIn: start }));
vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));

import { useSuiteStore } from '@/stores/suiteStore';
import { LoginForm } from './LoginForm';

beforeEach(() => {
  vi.clearAllMocks();
  sessionStorage.clear();
  useSuiteStore.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'harbour', public: false } });
});

describe('LoginForm under Yard', () => {
  it('leads with Continue with Yard and starts the sign-in', () => {
    render(<LoginForm />);
    fireEvent.click(screen.getByRole('button', { name: 'Continue with Yard' }));
    expect(start).toHaveBeenCalledWith('https://box.local', 'harbour');
    expect(screen.getByText(/Signed in to Yard: one tap/)).toBeVisible();
  });

  it('shows only Continue with Yard: no password form, owner link or invitation text', () => {
    render(<LoginForm />);
    expect(screen.queryByLabelText(/^password$/i)).toBeNull();
    expect(screen.queryByLabelText(/e-?mail/i)).toBeNull();
    expect(screen.queryByRole('button', { name: /owner sign-in/i })).toBeNull();
    expect(screen.queryByText(/invitation link/)).toBeNull();
    expect(screen.getAllByRole('button')).toHaveLength(1);
  });
});

describe('LoginForm on a public name (Yard gate)', () => {
  it('goes straight to Yard once per tab and keeps the button for a retry', async () => {
    useSuiteStore.setState({ info: { managed: true, yardUrl: 'https://signin.example.net', clientId: 'harbour', public: true } });
    const { unmount } = render(<LoginForm />);
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    expect(start).toHaveBeenCalledWith('https://signin.example.net', 'harbour');
    unmount();
    render(<LoginForm />); // a refusal sends the person back here: no second automatic redirect
    await new Promise((r) => setTimeout(r, 20));
    expect(start).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Continue with Yard' }));
    expect(start).toHaveBeenCalledTimes(2);
  });

  it('does not redirect on the home name', async () => {
    render(<LoginForm />);
    await new Promise((r) => setTimeout(r, 20));
    expect(start).not.toHaveBeenCalled();
  });
});
