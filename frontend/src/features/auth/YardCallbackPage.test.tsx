/**
 * @file YardCallbackPage.test.tsx
 * @description The /suite/callback page: it posts the token with the saved nonce and lands where the person started; a state that was not started here, or a refused sign-in, says so.
 */
import { render, screen, waitFor } from '@testing-library/react';
import { ClientResponseError } from 'pocketbase';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const fake = vi.hoisted(() => ({ replace: vi.fn(), login: vi.fn() }));
vi.mock('@tanstack/react-router', () => ({ useRouter: () => ({ history: { replace: fake.replace } }) }));
vi.mock('@/api/suiteApi', async (original) => ({
  ...(await original<typeof import('@/api/suiteApi')>()),
  fetchSuiteInfo: vi.fn(() => Promise.resolve({ managed: true, yardUrl: 'https://box.local', clientId: 'harbour', public: false })),
}));

import { useAuthStore } from '@/stores/authStore';
import { YardCallbackPage } from './YardCallbackPage';

function arrive(fragment: string, saved?: { state: string; nonce: string; returnTo: string }) {
  sessionStorage.clear();
  if (saved) sessionStorage.setItem('harbour-yard-signin', JSON.stringify(saved));
  window.history.replaceState(null, '', `/suite/callback${fragment}`);
}

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ loginWithYard: fake.login });
});

describe('YardCallbackPage', () => {
  it('signs in with the saved nonce, clears the fragment and lands where the person started', async () => {
    fake.login.mockResolvedValue(undefined);
    arrive('#id_token=a.b.c&state=s1', { state: 's1', nonce: 'n1', returnTo: '/pages/today' });
    render(<YardCallbackPage />);
    await waitFor(() => expect(fake.replace).toHaveBeenCalledWith('/pages/today'));
    expect(fake.login).toHaveBeenCalledWith('a.b.c', 'n1');
    expect(window.location.hash).toBe('');
  });

  it('refuses a link that was not started here, without posting', async () => {
    arrive('#id_token=a.b.c&state=other', { state: 's1', nonce: 'n1', returnTo: '/' });
    render(<YardCallbackPage />);
    expect(await screen.findByText('This sign-in link was not started here. Try again.')).toBeVisible();
    expect(fake.login).not.toHaveBeenCalled();
    expect(await screen.findByRole('button', { name: 'Try again with Yard' })).toBeVisible();
  });

  it('shows why a refused sign-in failed', async () => {
    fake.login.mockRejectedValue(new ClientResponseError({ status: 403, response: { message: 'You don’t have access to Harbour. Ask your Yard admin.' } }));
    arrive('#id_token=a.b.c&state=s1', { state: 's1', nonce: 'n1', returnTo: '/' });
    render(<YardCallbackPage />);
    expect(await screen.findByText('You don’t have access to Harbour. Ask your Yard admin.')).toBeVisible();
    expect(fake.replace).not.toHaveBeenCalled();
  });
});
