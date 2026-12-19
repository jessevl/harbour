/**
 * @file persistStorage.test.ts
 * @description Harbour asks the browser to keep its storage: after a sign-in always (unless it is persistent already), otherwise once per device; a browser without the API, or one that throws, asks nothing and breaks nothing.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { askPersistentStorage } from './persistStorage';

const kept = new Map<string, string>();
const persist = vi.fn(async () => true);
const persisted = vi.fn(async () => false);

beforeEach(() => {
  kept.clear();
  persist.mockClear();
  persisted.mockReset();
  persisted.mockResolvedValue(false);
  vi.stubGlobal('window', { localStorage: { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) } });
  vi.stubGlobal('navigator', { storage: { persist, persisted } });
});

afterEach(() => vi.unstubAllGlobals());

describe('asking for persistent storage', () => {
  it('asks after a sign-in, every time, and says what the browser answered', async () => {
    expect(await askPersistentStorage(true)).toBe(true);
    expect(await askPersistentStorage(true)).toBe(true);
    expect(persist).toHaveBeenCalledTimes(2);
  });

  it('asks a device that was never asked once at start, and not again', async () => {
    await askPersistentStorage(false);
    await askPersistentStorage(false);
    expect(persist).toHaveBeenCalledOnce();
  });

  it('asks nothing when the storage is persistent already', async () => {
    persisted.mockResolvedValue(true);
    expect(await askPersistentStorage(true)).toBe(true);
    expect(persist).not.toHaveBeenCalled();
  });

  it('does nothing in a browser without the API, and never rejects', async () => {
    vi.stubGlobal('navigator', {});
    expect(await askPersistentStorage(true)).toBeNull();
    vi.stubGlobal('navigator', { storage: { persist: () => Promise.reject(new Error('no')) } });
    expect(await askPersistentStorage(true)).toBeNull();
  });
});
