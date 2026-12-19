/**
 * @file followSession.test.ts
 * @description Following the session across tabs: a session ended in another tab signs this one out and reloads it; another person's sign-in stored by another tab (an invitation accepted there) reloads this one, so nothing of the previous person stays in its memory; the same person's fresh token, and this tab's own switch to another person, do not reload.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ change: null as ((isValid: boolean, personId: string | null) => void) | null, drop: vi.fn(async () => undefined) }));
vi.mock('@/sync/browserPush', () => ({ dropBrowserPush: mocks.drop }));
vi.mock('@/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api')>()),
  onAuthChange: (callback: (isValid: boolean, personId: string | null) => void) => {
    mocks.change = callback;
    return () => undefined;
  },
  onAuthError: () => () => undefined,
}));

import { followSession, useAuthStore } from './authStore';

const reload = vi.fn();
const assign = vi.fn();

beforeEach(() => {
  reload.mockClear();
  assign.mockClear();
  vi.stubGlobal('window', { location: { reload, assign } });
  useAuthStore.setState({ phase: 'ready', me: { id: 'jelle', email: 'j@x.test', name: 'Jelle', initial: 'J' } });
  followSession();
});

describe('following the session', () => {
  it('does nothing for the same person’s fresh token', () => {
    mocks.change?.(true, 'jelle');
    expect(reload).not.toHaveBeenCalled();
    expect(useAuthStore.getState().phase).toBe('ready');
  });

  it('reloads when another tab stored someone else’s sign-in', () => {
    mocks.change?.(true, 'mila');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('does not reload under this tab’s own switch to another person (an invitation accepted here); that loads the app afresh itself', async () => {
    await useAuthStore.getState().switchPerson(async () => mocks.change?.(true, 'mila'), '/onboarding');
    expect(reload).not.toHaveBeenCalled();
    expect(assign).toHaveBeenCalledWith('/onboarding');
    // The previous person's push subscription ends before the page goes.
    expect(mocks.drop).toHaveBeenCalledWith(false);
  });

  it('signs out and reloads when another tab ended the session', () => {
    mocks.change?.(false, null);
    expect(useAuthStore.getState().phase).toBe('signed-out');
    expect(reload).toHaveBeenCalledOnce();
  });
});
