/**
 * @file useConnectionStatus.test.tsx
 * @description The connection watcher: a failed API request checks the server at once, a server that is down is asked again every 5 s, and when it answers the state returns to online and onReconnect runs. Uses fake timers and a fake health endpoint.
 */
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DOWN_POLL_MS, useConnectionStatus } from './useConnectionStatus';

const api = vi.hoisted(() => ({ listener: null as null | (() => void) }));
vi.mock('@/api', () => ({
  pb: { baseURL: '' },
  onRequestFailure: (listener: () => void) => {
    api.listener = listener;
    return () => {
      api.listener = null;
    };
  },
}));

let healthy = true;
const fetchMock = vi.fn(() => Promise.resolve({ ok: healthy } as Response));

beforeEach(() => {
  vi.useFakeTimers();
  healthy = true;
  fetchMock.mockClear();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('useConnectionStatus', () => {
  it('checks the server at once when a request failed', async () => {
    const { result } = renderHook(() => useConnectionStatus());
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current.state).toBe('online');
    fetchMock.mockClear();
    healthy = false;
    await act(async () => {
      api.listener?.();
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(result.current.state).toBe('backend-down');
  });

  it('asks every 5 s while down, then goes online and calls onReconnect', async () => {
    const onReconnect = vi.fn();
    healthy = false;
    const { result } = renderHook(() => useConnectionStatus({ onReconnect }));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current.state).toBe('backend-down');
    fetchMock.mockClear();
    await act(() => vi.advanceTimersByTimeAsync(DOWN_POLL_MS));
    await act(() => vi.advanceTimersByTimeAsync(DOWN_POLL_MS));
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(onReconnect).not.toHaveBeenCalled();
    healthy = true;
    await act(() => vi.advanceTimersByTimeAsync(DOWN_POLL_MS));
    expect(result.current.state).toBe('online');
    expect(onReconnect).toHaveBeenCalledTimes(1);
    fetchMock.mockClear();
    await act(() => vi.advanceTimersByTimeAsync(DOWN_POLL_MS));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('shares one check between requests that fail together', async () => {
    renderHook(() => useConnectionStatus());
    await act(() => vi.advanceTimersByTimeAsync(0));
    fetchMock.mockClear();
    await act(async () => {
      api.listener?.();
      api.listener?.();
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
