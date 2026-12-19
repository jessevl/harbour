/**
 * @file windows.ts
 * @description The calendar window cache. A view asks for a window (`from`, `to`, the zone, the collections): the cached answer is shown at once, then `GET /api/calendar/range` follows with the cached `version` as `If-None-Match` (a 304 keeps the cache and costs no body). Windows are kept in IndexedDB, at most 16, least recently used dropped. Queued writes are applied on every read of a window (not stored in it), so an optimistic change shows at once and never flickers away when a window arrives meanwhile. Open windows are remembered so a realtime message or a reconnect can refetch them, and the neighbours of the current week are fetched in the background.
 * Used by: the calendar store, the operations and the realtime manager.
 */
import { getRange, type RangeRequest, type RangeResult } from '@/api/calendarApi';
import type { RangeAnswer } from '@/api/davTypes';
import { syncEvents } from '../engine/events';
import { noteCollectionVersion } from '../engine/versions';
import { MAX_WINDOWS, offlineDb, pendingOps, type WindowRecord } from '../offlineDb';
import { applyQueued, withoutUndone } from './optimistic';

export interface WindowSpec {
  from: string;
  to: string;
  tz: string;
  /** Left out for every visible calendar. */
  collections?: string[];
}

function hashOf(ids: readonly string[] | undefined): string {
  if (!ids || ids.length === 0) return 'all';
  let hash = 5381;
  for (const ch of [...ids].sort().join(',')) hash = ((hash * 33) ^ ch.charCodeAt(0)) >>> 0;
  return hash.toString(36);
}

/** The cache key of a window: `from|to|tz|collectionsHash`. */
export function windowKey(spec: WindowSpec): string {
  return `${spec.from}|${spec.to}|${spec.tz}|${hashOf(spec.collections)}`;
}

export type WindowSource = 'network' | 'not-modified' | 'offline';

export interface LoadedWindow {
  answer: RangeAnswer;
  source: WindowSource;
}

type RangeFetcher = (request: RangeRequest) => Promise<RangeResult>;

/** The cached answer with the queued writes applied, or undefined. */
export async function readWindow(spec: WindowSpec): Promise<RangeAnswer | undefined> {
  const record = await offlineDb.windows.get(windowKey(spec));
  return record ? withQueued(record.payload) : undefined;
}

async function withQueued(answer: RangeAnswer): Promise<RangeAnswer> {
  const queue = await pendingOps();
  return withoutUndone(queue).reduce((next, op) => applyQueued(next, op), answer);
}

async function trim(): Promise<void> {
  const count = await offlineDb.windows.count();
  if (count <= MAX_WINDOWS) return;
  const oldest = await offlineDb.windows.orderBy('fetchedAt').limit(count - MAX_WINDOWS).primaryKeys();
  await offlineDb.windows.bulkDelete(oldest);
}

async function store(spec: WindowSpec, answer: RangeAnswer): Promise<void> {
  const record: WindowRecord = { key: windowKey(spec), version: answer.version, fetchedAt: Date.now(), payload: answer };
  await offlineDb.transaction('rw', offlineDb.windows, offlineDb.objects, offlineDb.meals, async () => {
    await offlineDb.windows.put(record);
    await offlineDb.objects.bulkPut(answer.objects);
    await offlineDb.meals.bulkPut(answer.meals);
  });
  for (const collection of answer.collections) noteCollectionVersion(collection.id, collection.modseq, collection.ruleEpoch);
  await trim();
}

/** Requests in flight, by window and version asked: a second ask for the same window (the screen's, while startup's early one is still on the wire) shares the one request. */
const inFlight = new Map<string, Promise<RangeResult>>();

function fetchOnce(fetchRange: RangeFetcher, key: string, request: RangeRequest): Promise<RangeResult> {
  // Only the real request is shared; a test's own fetcher is called as it is.
  if (fetchRange !== getRange) return fetchRange(request);
  const id = `${key}|${request.ifNoneMatch ?? ''}`;
  const running = inFlight.get(id);
  if (running) return running;
  const started = fetchRange(request).finally(() => inFlight.delete(id));
  inFlight.set(id, started);
  return started;
}

/**
 * Loads a window: `onCached` gets the cached answer first when there is one, then the server is asked with the cached version.
 * A 304 keeps the cache; a failed request (offline) falls back to the cache and rejects only when there is none.
 */
export async function loadWindow(spec: WindowSpec, onCached?: (answer: RangeAnswer) => void, fetchRange: RangeFetcher = getRange): Promise<LoadedWindow> {
  const key = windowKey(spec);
  const cached = await offlineDb.windows.get(key);
  if (cached) onCached?.(await withQueued(cached.payload));
  try {
    const result = await fetchOnce(fetchRange, key, { from: spec.from, to: spec.to, tz: spec.tz, ...(spec.collections ? { collections: spec.collections } : {}), ...(cached ? { ifNoneMatch: cached.version } : {}) });
    if (result.status === 'not-modified' && cached) {
      await offlineDb.windows.update(key, { fetchedAt: Date.now() });
      return { answer: await withQueued(cached.payload), source: 'not-modified' };
    }
    if (result.status !== 'ok') throw new Error('The server said the window is unchanged, but none is cached');
    await store(spec, result.answer);
    return { answer: await withQueued(result.answer), source: 'network' };
  } catch (error) {
    if (cached) return { answer: await withQueued(cached.payload), source: 'offline' };
    throw error;
  }
}

const open = new Map<string, { spec: WindowSpec; watchers: number }>();

/**
 * Marks a window as open (shown); returns the function that closes it. Open windows are refetched after changes elsewhere.
 * Several watchers of one window (the calendar's week, the reminders' and Meals' same week) each close only their own
 * watch: the window stays open until the last one closes it.
 */
export function watchWindow(spec: WindowSpec): () => void {
  const key = windowKey(spec);
  const entry = open.get(key);
  if (entry) entry.watchers += 1;
  else open.set(key, { spec, watchers: 1 });
  let closed = false;
  return () => {
    if (closed) return;
    closed = true;
    const now = open.get(key);
    if (!now) return;
    now.watchers -= 1;
    if (now.watchers <= 0) open.delete(key);
  };
}

/** Refetches every open window, in the conditional way, and tells the views when one changed. */
export async function refetchOpenWindows(fetchRange: RangeFetcher = getRange): Promise<void> {
  let changed = false;
  for (const { spec } of [...open.values()]) {
    try {
      const loaded = await loadWindow(spec, undefined, fetchRange);
      if (loaded.source === 'network') changed = true;
    } catch {
      // Offline: the cached answer stays.
    }
  }
  if (changed) syncEvents.emit({ type: 'windows-changed' });
}

/** Fetches a window into the cache without showing it (the next and previous week); its answer, or null when it failed. */
export async function prefetchWindow(spec: WindowSpec, fetchRange: RangeFetcher = getRange): Promise<RangeAnswer | null> {
  try {
    return (await loadWindow(spec, undefined, fetchRange)).answer;
  } catch {
    // A prefetch that fails costs nothing.
    return null;
  }
}
