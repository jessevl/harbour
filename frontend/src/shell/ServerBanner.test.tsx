/**
 * @file ServerBanner.test.tsx
 * @description The banner shows while the server does not answer and the network is up, says its words in a status region, and goes when the server answers again; a dropped network does not show it.
 */
import { act, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { useSyncStore } from '@/stores/syncStore';
import { ServerBanner } from './ServerBanner';
import { OFFLINE_BANNER_TEXT, SERVER_BANNER_TEXT, useServerBannerVisible } from './useServerBanner';

function Host({ phone = false }: { phone?: boolean }) {
  return useServerBannerVisible(phone) ? <ServerBanner /> : null;
}

beforeEach(() => useSyncStore.setState({ isOnline: true, backendDown: false }));

describe('ServerBanner', () => {
  it('shows while the server is down and goes when it answers', () => {
    render(<Host />);
    expect(screen.queryByRole('status')).toBeNull();
    act(() => useSyncStore.getState().setBackendDown(true));
    expect(screen.getByRole('status').textContent).toBe(SERVER_BANNER_TEXT);
    expect(SERVER_BANNER_TEXT).toBe('Harbour is not reachable. Changes are kept and sent when it is back.');
    act(() => useSyncStore.getState().setBackendDown(false));
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('stays away when the browser network dropped', () => {
    useSyncStore.setState({ isOnline: false, backendDown: false });
    render(<Host />);
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('says "Offline · changes are kept" on a phone that has no network', () => {
    useSyncStore.setState({ isOnline: false, backendDown: false });
    render(<Host phone />);
    expect(screen.getByRole('status').textContent).toBe(OFFLINE_BANNER_TEXT);
    expect(OFFLINE_BANNER_TEXT).toBe('Offline · changes are kept');
    act(() => useSyncStore.getState().setOnline(true));
    expect(screen.queryByRole('status')).toBeNull();
  });
});
