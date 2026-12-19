/**
 * @file signOut.test.ts
 * @description Signing out empties the device. With no changes waiting it signs out at once; with changes not sent it asks first ("3 changes not sent yet"), keeps them if the person stays, and drops them if the person signs out anyway. Every way out ends this browser's push subscription (telling the server when the session still can), and a sign-out ends the browser's session at the server first; a session that expired keeps the changes for the same person's next sign-in, which sends them; a password change keeps this browser's subscription.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ clear: vi.fn(), everywhere: vi.fn(), password: vi.fn(), drop: vi.fn(), keep: vi.fn(), endSession: vi.fn() }));
vi.mock('@/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api')>()),
  pb: { authStore: { record: null, clear: mocks.clear } },
  signOutEverywhere: mocks.everywhere,
  changePassword: mocks.password,
  endThisSession: mocks.endSession,
}));
vi.mock('@/sync/browserPush', () => ({ dropBrowserPush: mocks.drop, keepBrowserPushAcross: mocks.keep }));

import { claimDevice } from '@/sync/deviceOwner';
import { enqueue, offlineDb, pendingOps } from '@/sync/offlineDb';
import { useAuthStore } from './authStore';

// The suite runs in node: a Map behind the parts of Storage the sign-out touches.
const kept = new Map<string, string>();
const fakeStorage = {
  clear: () => kept.clear(),
  getItem: (k: string) => kept.get(k) ?? null,
  setItem: (k: string, v: string) => void kept.set(k, v),
  removeItem: (k: string) => void kept.delete(k),
  key: (i: number) => [...kept.keys()][i] ?? null,
  get length() {
    return kept.size;
  },
};
vi.stubGlobal('window', { localStorage: fakeStorage });

beforeEach(async () => {
  mocks.clear.mockReset();
  mocks.everywhere.mockReset();
  mocks.password.mockReset();
  mocks.drop.mockReset();
  mocks.drop.mockResolvedValue(undefined);
  mocks.keep.mockReset();
  mocks.endSession.mockReset();
  mocks.endSession.mockResolvedValue(undefined);
  mocks.keep.mockImplementation((change: () => Promise<unknown>) => change());
  fakeStorage.clear();
  await Promise.all(offlineDb.tables.map((t) => t.clear()));
  await claimDevice('jelle');
  await offlineDb.cards.put({ id: 'c1', book: 'mine', folder: '', sortName: 'private' } as never);
  useAuthStore.setState({ phase: 'ready', me: { id: 'jelle', email: 'j@x.test', name: 'Jelle', initial: 'J' }, unsentOnSignOut: 0 });
});

describe('signing out', () => {
  it('empties the device at once when nothing waits', async () => {
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(useAuthStore.getState().phase).toBe('signed-out'));
    await vi.waitFor(async () => expect(await offlineDb.cards.count()).toBe(0));
    expect(mocks.clear).toHaveBeenCalled();
  });

  it('unsubscribes this browser from the person’s push, asking the server while the session is still valid', async () => {
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(mocks.clear).toHaveBeenCalled());
    expect(mocks.drop).toHaveBeenCalledWith(true);
    // The server's delete needs the token: it goes first.
    expect(mocks.drop.mock.invocationCallOrder[0]).toBeLessThan(mocks.clear.mock.invocationCallOrder[0] ?? 0);
  });

  it('ends this browser’s session at the server while the token still works', async () => {
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(mocks.clear).toHaveBeenCalled());
    expect(mocks.endSession).toHaveBeenCalledOnce();
    expect(mocks.endSession.mock.invocationCallOrder[0]).toBeLessThan(mocks.clear.mock.invocationCallOrder[0] ?? 0);
  });

  it('asks first when changes were not sent, and keeps them if the person stays', async () => {
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    await enqueue({ hlc: 'b', op: 'card.delete', target: 'c2', body: null });
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(useAuthStore.getState().unsentOnSignOut).toBe(2));
    expect(useAuthStore.getState().phase).toBe('ready');
    useAuthStore.getState().cancelSignOut();
    expect(useAuthStore.getState().unsentOnSignOut).toBe(0);
    expect(await offlineDb.queue.count()).toBe(2);
    expect(await offlineDb.cards.count()).toBe(1);
  });

  it('drops the changes and empties the device once the person confirms', async () => {
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(useAuthStore.getState().unsentOnSignOut).toBe(1));
    useAuthStore.getState().confirmSignOut();
    await vi.waitFor(() => expect(useAuthStore.getState().phase).toBe('signed-out'));
    await vi.waitFor(async () => expect(await offlineDb.queue.count()).toBe(0));
    expect(await offlineDb.cards.count()).toBe(0);
  });

  it('forgets what the browser kept about the person', async () => {
    fakeStorage.setItem('harbour-mail-pane:jelle', '{}');
    fakeStorage.setItem('harbour-household-zone', 'Europe/Amsterdam');
    fakeStorage.setItem('unrelated', 'stays');
    useAuthStore.getState().signOut();
    await vi.waitFor(() => expect(useAuthStore.getState().phase).toBe('signed-out'));
    await vi.waitFor(() => expect(fakeStorage.getItem('harbour-mail-pane:jelle')).toBeNull());
    expect(fakeStorage.getItem('harbour-household-zone')).toBeNull();
    expect(fakeStorage.getItem('unrelated')).toBe('stays');
  });
});

describe('a session that expired', () => {
  it('keeps the changes not sent and sends them as the same person after the sign-in; this browser leaves push', async () => {
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    useAuthStore.setState({ sessionExpired: true });
    useAuthStore.getState().endExpiredSession();
    await vi.waitFor(() => expect(mocks.clear).toHaveBeenCalled());
    await vi.waitFor(async () => expect(await offlineDb.cards.count()).toBe(0));
    expect(mocks.drop).toHaveBeenCalledWith(false);
    expect(mocks.endSession).not.toHaveBeenCalled(); // the server ended it already
    expect(useAuthStore.getState().sessionExpired).toBe(false);
    // The sign-in that follows (login claims the device for the person signing in):
    await claimDevice('jelle');
    expect((await pendingOps()).map((op) => [op.op, op.owner])).toEqual([['card.delete', 'jelle']]);
  });
});

describe('changing the password', () => {
  it('keeps this browser’s push subscription across the change, which removes them all at the server', async () => {
    mocks.password.mockResolvedValue(undefined);
    await useAuthStore.getState().changePassword('old-password', 'new-password!');
    expect(mocks.keep).toHaveBeenCalledOnce();
    expect(mocks.password).toHaveBeenCalledWith('old-password', 'new-password!');
  });
});

describe('signing out everywhere', () => {
  it('asks the server, then signs out here and empties the device', async () => {
    mocks.everywhere.mockResolvedValue(undefined);
    await useAuthStore.getState().signOutEverywhere();
    expect(mocks.everywhere).toHaveBeenCalledOnce();
    // The server removed every subscription of the person; this browser only unsubscribes.
    expect(mocks.drop).toHaveBeenCalledWith(false);
    expect(mocks.clear).toHaveBeenCalled();
    expect(useAuthStore.getState().phase).toBe('signed-out');
    await vi.waitFor(async () => expect(await offlineDb.cards.count()).toBe(0));
  });

  it('stays signed in when the server could not do it', async () => {
    mocks.everywhere.mockRejectedValue(new Error('down'));
    await expect(useAuthStore.getState().signOutEverywhere()).rejects.toThrow('down');
    expect(mocks.clear).not.toHaveBeenCalled();
    expect(useAuthStore.getState().phase).toBe('ready');
    expect(await offlineDb.cards.count()).toBe(1);
  });
});
