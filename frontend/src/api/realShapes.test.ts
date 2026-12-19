/**
 * @file realShapes.test.ts
 * @description The real server leaves out `for` of an instance when unset, and answers an import over 200 cards with a job to follow; the clients read both without a null check at the call sites.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';

const send = vi.fn();
vi.mock('./client', () => ({ pb: { send: (...args: unknown[]) => send(...args) } }));

import { getRange } from './calendarApi';
import { followImportJob } from './contactsApi';

const bare = { key: 'a', object: 'a', collection: 'c', recurrenceId: null, override: false, start: '2026-11-09T09:00:00+01:00', end: '2026-11-09T10:00:00+01:00', allDay: false, summary: 'Deep work', lanes: [], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null };

beforeEach(() => send.mockReset());

describe('instances without the optional fields', () => {
  it('get an empty `for` from a range', async () => {
    send.mockResolvedValueOnce({ tz: 'UTC', from: '2026-11-09', to: '2026-11-16', version: 'v', collections: [], objects: [], instances: [bare], meals: [], birthdays: [], status: {} });
    const result = await getRange({ from: '2026-11-09', to: '2026-11-16' });
    expect(result.status).toBe('ok');
    if (result.status !== 'ok') return;
    expect(result.answer.instances[0]).toMatchObject({ for: [] });
  });
});

describe('followImportJob', () => {
  it('polls until the job is done and returns its result', async () => {
    send.mockResolvedValueOnce({ id: 'j', state: 'running', done: 100, total: 300 }).mockResolvedValueOnce({ id: 'j', state: 'done', done: 300, total: 300, result: { added: 290, merged: 5, skipped: 5, failed: [] } });
    vi.useFakeTimers();
    const seen: number[] = [];
    const promise = followImportJob('j', (status) => seen.push(status.done));
    await vi.advanceTimersByTimeAsync(1500);
    await expect(promise).resolves.toEqual({ added: 290, merged: 5, skipped: 5, failed: [] });
    vi.useRealTimers();
    expect(seen).toEqual([100, 300]);
  });

  it('throws the job’s error when it failed', async () => {
    send.mockResolvedValueOnce({ id: 'j', state: 'failed', error: 'bad file', done: 0, total: 1 });
    await expect(followImportJob('j', () => undefined)).rejects.toThrow('bad file');
  });
});
