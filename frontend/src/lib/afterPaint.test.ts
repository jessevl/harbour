/**
 * @file afterPaint.test.ts
 * @description afterPaint waits for the next frame and the task after it, and gives up after its limit when no frame comes.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { afterPaint } from './afterPaint';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('afterPaint', () => {
  it('resolves after the frame callback and one more task', async () => {
    vi.useFakeTimers();
    let frame: () => void = () => undefined;
    vi.stubGlobal('requestAnimationFrame', (cb: () => void) => {
      frame = cb;
      return 1;
    });
    const seen: string[] = [];
    void afterPaint().then(() => seen.push('done'));
    await vi.advanceTimersByTimeAsync(10);
    expect(seen).toEqual([]);
    frame();
    await vi.advanceTimersByTimeAsync(1);
    expect(seen).toEqual(['done']);
  });

  it('gives up after its limit when no frame comes', async () => {
    vi.useFakeTimers();
    vi.stubGlobal('requestAnimationFrame', () => 1);
    const seen: string[] = [];
    void afterPaint(50).then(() => seen.push('done'));
    await vi.advanceTimersByTimeAsync(49);
    expect(seen).toEqual([]);
    await vi.advanceTimersByTimeAsync(2);
    expect(seen).toEqual(['done']);
  });
});

describe('afterPaint with a settle time', () => {
  it('waits that long after the frame', async () => {
    vi.useFakeTimers();
    let frame: () => void = () => undefined;
    vi.stubGlobal('requestAnimationFrame', (cb: () => void) => {
      frame = cb;
      return 1;
    });
    const seen: string[] = [];
    void afterPaint(500, 40).then(() => seen.push('done'));
    frame();
    await vi.advanceTimersByTimeAsync(39);
    expect(seen).toEqual([]);
    await vi.advanceTimersByTimeAsync(2);
    expect(seen).toEqual(['done']);
  });
});
