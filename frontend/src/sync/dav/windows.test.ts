/**
 * @file windows.test.ts
 * @description The window cache: a cached answer is shown first, the request carries its version and a 304 keeps the cache, a changed answer replaces it, an offline fetch falls back to the cache, at most 12 windows stay (least recently used dropped), and queued writes show on every read without being stored. A window two views watch stays open until both close it.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { RangeAnswer } from '@/api/davTypes';
import type { RangeRequest, RangeResult } from '@/api/calendarApi';
import { queuePatch } from './operations';
import { MAX_WINDOWS, offlineDb } from '../offlineDb';
import { loadWindow, readWindow, refetchOpenWindows, watchWindow, windowKey, type WindowSpec } from './windows';

const spec: WindowSpec = { from: '2026-11-09', to: '2026-11-16', tz: 'Europe/Amsterdam' };
const week = (): RangeAnswer => buildH3Range(H3_DEFAULT_PEOPLE);

beforeEach(async () => {
  await Promise.all([offlineDb.windows.clear(), offlineDb.objects.clear(), offlineDb.queue.clear(), offlineDb.meals.clear()]);
});

describe('the window cache', () => {
  it('keys a window by its dates, zone and collections, whatever the order of the collections', () => {
    expect(windowKey(spec)).toBe(windowKey({ ...spec }));
    expect(windowKey({ ...spec, collections: ['a', 'b'] })).toBe(windowKey({ ...spec, collections: ['b', 'a'] }));
    expect(windowKey({ ...spec, collections: ['a'] })).not.toBe(windowKey(spec));
    expect(windowKey({ ...spec, tz: 'UTC' })).not.toBe(windowKey(spec));
  });

  it('fetches without a version the first time and stores the answer', async () => {
    const fetchRange = vi.fn<(request: RangeRequest) => Promise<RangeResult>>(async () => ({ status: 'ok', answer: week() }));
    const loaded = await loadWindow(spec, undefined, fetchRange);
    expect(loaded.source).toBe('network');
    expect(fetchRange.mock.calls[0]?.[0]).not.toHaveProperty('ifNoneMatch');
    expect((await offlineDb.windows.get(windowKey(spec)))?.version).toBe('b41c-h3');
    expect(await offlineDb.objects.count()).toBe(23);
  });

  it('shows the cache first, asks with its version, and keeps it on a 304', async () => {
    await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: week() }));
    const shown: RangeAnswer[] = [];
    let asked: RangeRequest | null = null;
    const loaded = await loadWindow(spec, (answer) => shown.push(answer), async (request) => {
      asked = request;
      return { status: 'not-modified' };
    });
    expect(shown).toHaveLength(1);
    expect(shown[0]?.instances).toHaveLength(23);
    expect(asked).toMatchObject({ ifNoneMatch: 'b41c-h3' });
    expect(loaded.source).toBe('not-modified');
    expect(loaded.answer.instances).toHaveLength(23);
  });

  it('replaces the cache when the server has a newer answer', async () => {
    await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: week() }));
    const newer = { ...week(), version: 'c52d', instances: week().instances.slice(0, 5) };
    const loaded = await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: newer }));
    expect(loaded.source).toBe('network');
    expect((await offlineDb.windows.get(windowKey(spec)))?.version).toBe('c52d');
  });

  it('falls back to the cache when the request fails, and rejects when there is none', async () => {
    const offline = async (): Promise<RangeResult> => {
      throw new Error('Failed to fetch');
    };
    await expect(loadWindow(spec, undefined, offline)).rejects.toThrow('Failed to fetch');
    await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: week() }));
    expect((await loadWindow(spec, undefined, offline)).source).toBe('offline');
  });

  it('keeps at most 12 windows and drops the least recently used', async () => {
    const fetchRange = async (request: RangeRequest): Promise<RangeResult> => ({ status: 'ok', answer: { ...week(), from: request.from, to: request.to } });
    for (let i = 1; i <= MAX_WINDOWS + 3; i++) {
      const day = String(i).padStart(2, '0');
      await loadWindow({ ...spec, from: `2027-01-${day}`, to: `2027-01-${day}` }, undefined, fetchRange);
      await new Promise((resolve) => setTimeout(resolve, 2));
    }
    expect(await offlineDb.windows.count()).toBe(MAX_WINDOWS);
    expect(await offlineDb.windows.get(windowKey({ ...spec, from: '2027-01-01', to: '2027-01-01' }))).toBeUndefined();
    expect(await offlineDb.windows.get(windowKey({ ...spec, from: '2027-01-15', to: '2027-01-15' }))).toBeDefined();
  });

  it('shows a queued write on every read without storing it, so a fresh window cannot flicker it away', async () => {
    await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: week() }));
    const football = week().instances.find((i) => i.summary === 'Football');
    expect(football?.summary).toBe('Football');
    await queuePatch('0bj3ct00000f001', { scope: 'occurrence', ...(football?.recurrenceId ? { recurrenceId: football.recurrenceId } : {}), to: { summary: 'Football cup' } });
    const read = await readWindow(spec);
    expect(read?.instances.find((i) => i.object === '0bj3ct00000f001')?.summary).toBe('Football cup');
    expect((await offlineDb.windows.get(windowKey(spec)))?.payload.instances.find((i) => i.object === '0bj3ct00000f001')?.summary).toBe('Football');
    // A window that arrives while the write waits still shows it.
    const loaded = await loadWindow(spec, undefined, async () => ({ status: 'ok', answer: { ...week(), version: 'new' } }));
    expect(loaded.answer.instances.find((i) => i.object === '0bj3ct00000f001')?.summary).toBe('Football cup');
  });
});

describe('open windows', () => {
  it('keeps a window two watchers share open until the last closes it, and a close twice counts once', async () => {
    const fetchRange = vi.fn<(request: RangeRequest) => Promise<RangeResult>>(async () => ({ status: 'ok', answer: week() }));
    const calendar = watchWindow(spec);
    const reminders = watchWindow(spec);
    reminders();
    reminders();
    await refetchOpenWindows(fetchRange);
    expect(fetchRange).toHaveBeenCalledTimes(1);
    calendar();
    fetchRange.mockClear();
    await refetchOpenWindows(fetchRange);
    expect(fetchRange).not.toHaveBeenCalled();
  });
});
