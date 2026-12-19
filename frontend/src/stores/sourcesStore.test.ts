/**
 * @file sourcesStore.test.ts
 * @description The buoy's source list is read again once the realtime subscription is held, so a change that happened while the stream was connecting is not lost until the minute poll.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';

const getSources = vi.fn(async () => [] as unknown[]);
let held: (() => void) | undefined;

vi.mock('@/api/connectorsApi', () => ({
  getSources: () => getSources(),
  subscribeSources: (_onChange: () => void, onSubscribed?: () => void) => {
    held = onSubscribed;
    return () => undefined;
  },
  subscribeConnectors: () => () => undefined,
}));

import { followSources } from './sourcesStore';

describe('followSources', () => {
  afterEach(() => {
    vi.useRealTimers();
    getSources.mockClear();
  });

  it('reads once at start and again when the subscription is held', async () => {
    vi.useFakeTimers();
    const stop = followSources();
    await vi.advanceTimersByTimeAsync(0);
    expect(getSources).toHaveBeenCalledTimes(1);
    held?.();
    await vi.advanceTimersByTimeAsync(300);
    expect(getSources).toHaveBeenCalledTimes(2);
    stop();
  });
});
