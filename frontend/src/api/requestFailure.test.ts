/**
 * @file requestFailure.test.ts
 * @description The API client's one hook point: a network error or a 502, 503 or 504 tells the listeners, an ordinary error status or an aborted request does not.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { onRequestFailure, pb } from './client';

afterEach(() => vi.unstubAllGlobals());

describe('request failures', () => {
  it('reports a 502, 503 or 504 answer but not other errors', () => {
    const listener = vi.fn();
    const off = onRequestFailure(listener);
    pb.afterSend?.(new Response('', { status: 404 }), {});
    expect(listener).not.toHaveBeenCalled();
    pb.afterSend?.(new Response('', { status: 500 }), {});
    expect(listener).not.toHaveBeenCalled();
    for (const status of [502, 503, 504]) pb.afterSend?.(new Response('', { status }), {});
    expect(listener).toHaveBeenCalledTimes(3);
    off();
  });

  it('reports a network error from any call, once, and rethrows it', async () => {
    const listener = vi.fn();
    const off = onRequestFailure(listener);
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('Failed to fetch'))));
    const sent = pb.beforeSend?.('/api/x', {});
    await expect(Promise.resolve(sent).then((s) => s?.options?.fetch?.('/api/x'))).rejects.toThrow('Failed to fetch');
    expect(listener).toHaveBeenCalledTimes(1);
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new DOMException('aborted', 'AbortError'))));
    const again = await Promise.resolve(pb.beforeSend?.('/api/x', {}));
    await expect(again?.options?.fetch?.('/api/x') ?? Promise.resolve()).rejects.toThrow();
    expect(listener).toHaveBeenCalledTimes(1);
    off();
  });
});
