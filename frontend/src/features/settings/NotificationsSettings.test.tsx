/**
 * @file NotificationsSettings.test.tsx
 * @description The states of Settings, Notifications: the browser that cannot receive push, one that blocked it, an iPhone that has to install Harbour first, a device that is still off (its switch off), and a device that is on with its switch rows (care, new mail with its preview and accounts, reminders), its changes sent to the server, and the other devices with Remove. The server and the browser are stood in for.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PushSubscriptionInfo } from '@/api/pushApi';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { usePushStore } from '@/stores/pushStore';
import { NotificationsSettings } from './NotificationsSettings';

const api = vi.hoisted(() => ({
  list: [] as PushSubscriptionInfo[],
  patch: vi.fn<(id: string, change: object) => Promise<void>>(async () => undefined),
  remove: vi.fn<(id: string) => Promise<void>>(async () => undefined),
}));
vi.mock('@/api/pushApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/pushApi')>()),
  listPushSubscriptions: async () => api.list,
  patchPushSubscription: async (id: string, change: object) => {
    await api.patch(id, change);
    return { ...(api.list.find((s) => s.id === id) as PushSubscriptionInfo), ...change };
  },
  removePushSubscription: api.remove,
}));
vi.mock('@/api/mailApi', () => ({
  listAccounts: async () => [
    { id: 'a1', name: 'Jelle', address: 'jelle@mail.test' },
    { id: 'a2', name: 'Home', address: 'home@mail.test' },
  ],
}));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => ({ id: 'u1', role: 'adult' }) }));
registerHarbourIcons();

const sub = (over: Partial<PushSubscriptionInfo> = {}): PushSubscriptionInfo => ({ id: 's1', endpoint: 'e1', label: 'iPhone · Safari', lastUsedAt: '', kinds: ['care'], mailAccounts: [], preview: true, ...over });

function browser(opts: { permission?: string; userAgent?: string; standalone?: boolean; endpoint?: string } = {}) {
  vi.stubGlobal('Notification', { permission: opts.permission ?? 'default', requestPermission: vi.fn() });
  vi.stubGlobal('PushManager', function PushManager() {});
  vi.stubGlobal('matchMedia', () => ({ matches: opts.standalone ?? false, addEventListener: () => undefined, removeEventListener: () => undefined }));
  const pushManager = { getSubscription: async () => (opts.endpoint ? { endpoint: opts.endpoint } : null) };
  Object.defineProperty(navigator, 'serviceWorker', { configurable: true, value: { getRegistration: async () => ({ pushManager }), ready: new Promise(() => undefined) } });
  Object.defineProperty(navigator, 'userAgent', { configurable: true, value: opts.userAgent ?? 'Mozilla/5.0 (Windows NT 10.0) Chrome/130.0 Safari/537.36' });
}

beforeEach(() => {
  api.list = [];
  api.patch.mockClear();
  api.remove.mockClear();
  usePushStore.setState({ subscriptions: [], endpoint: '', loaded: false, busy: false, error: null });
});
afterEach(() => {
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, 'serviceWorker');
});

describe('Notifications settings', () => {
  it('says so when the browser cannot receive push', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: false }));
    render(<NotificationsSettings />);
    expect(await screen.findByTestId('notifications-blocked')).toHaveTextContent('cannot receive notifications');
  });

  it('says notifications are blocked after the person said no', async () => {
    browser({ permission: 'denied' });
    render(<NotificationsSettings />);
    expect(await screen.findByTestId('notifications-blocked')).toHaveTextContent('Blocked');
  });

  it('asks an iPhone in a tab to add Harbour to the Home Screen', async () => {
    browser({ userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1' });
    render(<NotificationsSettings />);
    expect(await screen.findByTestId('notifications-blocked')).toHaveTextContent('Add to Home Screen');
  });

  it('offers to turn this device on while it is off', async () => {
    browser();
    render(<NotificationsSettings />);
    const on = await screen.findByRole('switch', { name: 'Notifications on this device' });
    expect(on).toBeEnabled();
    expect(on).toHaveAttribute('aria-checked', 'false');
    expect(screen.queryByTestId('notify-mail')).toBeNull();
  });

  it('shows the switches of a device that is on and sends each change', async () => {
    browser({ endpoint: 'e1' });
    api.list = [sub({ kinds: ['care', 'mail'] })];
    render(<NotificationsSettings />);
    expect(await screen.findByTestId('notifications-on')).toHaveTextContent('iPhone · Safari');
    expect(screen.getByRole('switch', { name: 'New mail' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('switch', { name: 'Event reminders' })).toHaveAttribute('aria-checked', 'false');

    fireEvent.click(screen.getByRole('switch', { name: 'Show sender and subject' }));
    await waitFor(() => expect(api.patch).toHaveBeenCalledWith('s1', { preview: false }));

    fireEvent.click(screen.getByRole('checkbox', { name: 'Home' }));
    await waitFor(() => expect(api.patch).toHaveBeenCalledWith('s1', { mailAccounts: ['a1'] }));

    fireEvent.click(screen.getByRole('switch', { name: 'Event reminders' }));
    await waitFor(() => expect(api.patch).toHaveBeenCalledWith('s1', { kinds: ['care', 'mail', 'reminder'] }));
  });

  it('lists the other devices with Remove', async () => {
    browser({ endpoint: 'e1' });
    api.list = [sub(), sub({ id: 's2', endpoint: 'e2', label: 'Windows · Chrome' })];
    render(<NotificationsSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'Remove Windows · Chrome' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith('s2'));
    expect(screen.queryByRole('button', { name: 'Remove iPhone · Safari' })).toBeNull();
  });
});
