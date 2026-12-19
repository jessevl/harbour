/**
 * @file startup.test.ts
 * @description The shell's start: a person with a session and a household kept on the device sees the app before the server has answered anything, a rejected session at refresh goes to sign-in and forgets the household (keeping the changes not sent for the same person's next sign-in), a first visit with nothing kept waits for the network, and a household that arrives replaces the kept one.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Household } from '@/api';
import { getAnswer, putAnswer } from '@/sync/answerCache';
import { claimDevice } from '@/sync/deviceOwner';
import { enqueue, offlineDb } from '@/sync/offlineDb';

const mocks = vi.hoisted(() => ({
  authenticated: true,
  record: { id: 'p1', email: 'jelle@x.test', name: 'Jelle', initial: 'J' } as Record<string, unknown> | null,
  getConfig: vi.fn(),
  authRefresh: vi.fn(),
}));

vi.mock('@/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api')>()),
  isAuthenticated: () => mocks.authenticated,
  getConfig: mocks.getConfig,
  // The household's own request and realtime channel are not under test; EventSource does not exist in jsdom.
  getHousehold: () => new Promise<never>(() => undefined),
  subscribeHousehold: () => Promise.resolve(() => Promise.resolve()),
  pb: { authStore: { get record() { return mocks.record; }, clear: vi.fn() }, collection: () => ({ authRefresh: mocks.authRefresh }) },
}));

import { useAuthStore } from './authStore';
import { useConfigStore } from './configStore';
import { useHouseholdStore } from './householdStore';

const household: Household = { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [] };
const config = { version: '1', serverName: 'Casa', needsSetup: false, fake: false, davUrl: '', publicUrl: '', contact: '' };
const never = () => new Promise<never>(() => undefined);

beforeEach(async () => {
  await Promise.all([offlineDb.answers.clear(), offlineDb.queue.clear()]);
  // The device is p1's, so what it kept is theirs to see (sync/deviceOwner.ts).
  await claimDevice('p1');
  mocks.authenticated = true;
  useAuthStore.setState({ phase: 'starting', me: null });
  useHouseholdStore.setState({ household: null });
  useConfigStore.setState({ isLoading: true });
  mocks.getConfig.mockReset();
  mocks.authRefresh.mockReset();
});

describe('the shell at startup', () => {
  it('opens from the kept household and config while the network has not answered', async () => {
    await putAnswer('household', household);
    await putAnswer('config', config);
    mocks.getConfig.mockImplementation(never);
    mocks.authRefresh.mockImplementation(never);
    void useAuthStore.getState().start();
    await vi.waitFor(() => expect(useAuthStore.getState().phase).toBe('ready'));
    expect(useHouseholdStore.getState().household?.name).toBe('Home');
    expect(useConfigStore.getState().config.serverName).toBe('Casa');
    expect(useAuthStore.getState().me?.id).toBe('p1');
  });

  it('sends a rejected session to sign-in and forgets the household', async () => {
    await putAnswer('household', household);
    mocks.getConfig.mockResolvedValue(config);
    const { ClientResponseError } = await import('pocketbase');
    mocks.authRefresh.mockRejectedValue(new ClientResponseError({ status: 401, response: { message: 'expired' } }));
    await useAuthStore.getState().start();
    expect(useAuthStore.getState().phase).toBe('signed-out');
    expect(useHouseholdStore.getState().household).toBeNull();
    await vi.waitFor(async () => expect(await getAnswer('household')).toBeUndefined());
  });

  it('keeps the changes not sent for the same person when the server rejects the session (401)', async () => {
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    mocks.getConfig.mockResolvedValue(config);
    const { ClientResponseError } = await import('pocketbase');
    mocks.authRefresh.mockRejectedValue(new ClientResponseError({ status: 401, response: { message: 'expired' } }));
    await useAuthStore.getState().start();
    expect(useAuthStore.getState().phase).toBe('signed-out');
    await vi.waitFor(async () => expect(await getAnswer('household')).toBeUndefined());
    expect((await offlineDb.queue.toArray()).map((op) => op.owner)).toEqual(['p1']);
  });

  it('drops them when the person no longer exists (404)', async () => {
    await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
    mocks.getConfig.mockResolvedValue(config);
    const { ClientResponseError } = await import('pocketbase');
    mocks.authRefresh.mockRejectedValue(new ClientResponseError({ status: 404, response: { message: 'gone' } }));
    await useAuthStore.getState().start();
    await vi.waitFor(async () => expect(await offlineDb.queue.count()).toBe(0));
  });

  it('waits for the network when nothing is kept', async () => {
    mocks.getConfig.mockImplementation(never);
    mocks.authRefresh.mockImplementation(never);
    void useAuthStore.getState().start();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(useAuthStore.getState().phase).toBe('starting');
  });

  it('keeps a household that arrives, replacing the kept one', async () => {
    await putAnswer('household', household);
    useHouseholdStore.getState().setHousehold({ ...household, name: 'Casa' });
    await vi.waitFor(async () => expect((await getAnswer<Household>('household'))?.body.name).toBe('Casa'));
  });
});

describe('a sign-in while the shell is still starting', () => {
  it('is not undone when the config answers later (the claim link, then onboarding)', async () => {
    mocks.authenticated = false;
    let answer: (value: typeof config) => void = () => undefined;
    mocks.getConfig.mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    const started = useAuthStore.getState().start();
    // adoptSession's effect: the claim's password signs the person in before the config has answered.
    useAuthStore.setState({ phase: 'ready', me: { id: 'p1', email: 'jelle@x.test', name: 'Jelle', initial: 'J' } });
    answer(config);
    await started;
    expect(useAuthStore.getState().phase).toBe('ready');
    expect(useAuthStore.getState().me?.id).toBe('p1');
  });
});
