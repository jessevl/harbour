/**
 * @file browserPush.test.ts
 * @description A push subscription ends with the session: sign-out deletes this browser's row at the server and unsubscribes it; a session already over (or a new person on the device) only unsubscribes; a server that does not answer does not keep the browser subscribed; a browser without a worker does nothing; a password change subscribes this browser again with the choices it had.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PushSubscriptionInfo } from '@/api/pushApi';

const api = vi.hoisted(() => ({
  listPushSubscriptions: vi.fn(),
  removePushSubscription: vi.fn(),
  addPushSubscription: vi.fn(),
  patchPushSubscription: vi.fn(),
}));
vi.mock('@/api/pushApi', () => api);

import { dropBrowserPush, keepBrowserPushAcross } from './browserPush';

const ENDPOINT = 'https://push.example/mine';
const row = (id: string, endpoint: string, over: Partial<PushSubscriptionInfo> = {}): PushSubscriptionInfo => ({ id, endpoint, label: 'iPad · Safari', lastUsedAt: '', kinds: ['care'], mailAccounts: [], preview: true, ...over });

let unsubscribe: ReturnType<typeof vi.fn>;

function withSubscription(present: boolean): void {
  unsubscribe = vi.fn(async () => true);
  const subscription = present ? { endpoint: ENDPOINT, unsubscribe, toJSON: () => ({ endpoint: ENDPOINT, keys: { p256dh: 'p', auth: 'a' } }) } : null;
  vi.stubGlobal('navigator', { serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => subscription } }) } });
}

beforeEach(() => {
  vi.clearAllMocks();
  api.listPushSubscriptions.mockResolvedValue([row('other', 'https://push.example/phone'), row('s1', ENDPOINT)]);
  api.removePushSubscription.mockResolvedValue(undefined);
  api.addPushSubscription.mockResolvedValue('s2');
  api.patchPushSubscription.mockResolvedValue(row('s2', ENDPOINT));
});

afterEach(() => vi.unstubAllGlobals());

describe('dropBrowserPush', () => {
  it('on sign-out deletes this browser’s row only, and unsubscribes', async () => {
    withSubscription(true);
    await dropBrowserPush(true);
    expect(api.removePushSubscription).toHaveBeenCalledExactlyOnceWith('s1');
    expect(unsubscribe).toHaveBeenCalledOnce();
  });

  it('for a session already over only unsubscribes (the server cannot be asked)', async () => {
    withSubscription(true);
    await dropBrowserPush(false);
    expect(api.listPushSubscriptions).not.toHaveBeenCalled();
    expect(unsubscribe).toHaveBeenCalledOnce();
  });

  it('unsubscribes even when the server refuses or does not answer', async () => {
    withSubscription(true);
    api.listPushSubscriptions.mockRejectedValue(Object.assign(new Error('Failed to fetch'), { status: 0 }));
    await dropBrowserPush(true);
    expect(unsubscribe).toHaveBeenCalledOnce();
  });

  it('does nothing without a subscription or a worker', async () => {
    withSubscription(false);
    await dropBrowserPush(true);
    expect(api.listPushSubscriptions).not.toHaveBeenCalled();
    vi.stubGlobal('navigator', {});
    await expect(dropBrowserPush(true)).resolves.toBeUndefined();
  });
});

describe('keepBrowserPushAcross (a password change)', () => {
  it('subscribes this browser again with its label and choices once the change is done', async () => {
    withSubscription(true);
    api.listPushSubscriptions.mockResolvedValue([row('s1', ENDPOINT, { kinds: ['care', 'mail'], mailAccounts: ['acc1'], preview: false })]);
    const order: string[] = [];
    api.addPushSubscription.mockImplementation(async () => {
      order.push('add');
      return 's2';
    });
    const result = await keepBrowserPushAcross(async () => {
      order.push('change');
      return 'ok';
    });
    expect(result).toBe('ok');
    expect(order).toEqual(['change', 'add']);
    expect(api.addPushSubscription).toHaveBeenCalledWith({ endpoint: ENDPOINT, keys: { p256dh: 'p', auth: 'a' }, label: 'iPad · Safari' });
    expect(api.patchPushSubscription).toHaveBeenCalledWith('s2', { kinds: ['care', 'mail'], mailAccounts: ['acc1'], preview: false });
    expect(unsubscribe).not.toHaveBeenCalled();
  });

  it('subscribes nothing when this browser had no row, and passes a failed change on', async () => {
    withSubscription(true);
    api.listPushSubscriptions.mockResolvedValue([row('other', 'https://push.example/phone')]);
    await keepBrowserPushAcross(async () => undefined);
    expect(api.addPushSubscription).not.toHaveBeenCalled();
    api.listPushSubscriptions.mockResolvedValue([row('s1', ENDPOINT)]);
    await expect(keepBrowserPushAcross(() => Promise.reject(new Error('wrong password')))).rejects.toThrow('wrong password');
    expect(api.addPushSubscription).not.toHaveBeenCalled();
  });
});
