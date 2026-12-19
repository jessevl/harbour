/**
 * @file duplicate.test.ts
 * @description Undo of Duplicate deletes the copy for good: the queued delete says `keep: false`, so nothing of it stays in Recently deleted.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Instance } from '@/api/davTypes';
import { duplicateEvent } from './duplicate';

const mocks = vi.hoisted(() => ({
  toastSuccess: vi.fn(),
  queueDelete: vi.fn(() => Promise.resolve(undefined)),
}));
vi.mock('@frameer/components', () => ({ toastSuccess: mocks.toastSuccess, toastError: vi.fn() }));
vi.mock('@/sync/dav/operations', () => ({ queueDelete: mocks.queueDelete }));
vi.mock('@/sync/dav/windows', () => ({ refetchOpenWindows: () => Promise.resolve() }));
vi.mock('@/api/calendarApi', async (original) => ({
  ...(await original<object>()),
  duplicateObject: () => Promise.resolve({ object: { id: 'copy1' }, instances: [] }),
  responseStatus: () => null,
}));

const original = { object: 'o1', summary: 'Football', start: '2026-11-11T16:45:00' } as unknown as Instance;

beforeEach(() => vi.clearAllMocks());

describe('duplicateEvent', () => {
  it('undoes by deleting the copy without keeping it in Recently deleted', async () => {
    await duplicateEvent(original);
    const undo = mocks.toastSuccess.mock.calls[0]?.[1] as () => void;
    undo();
    expect(mocks.queueDelete).toHaveBeenCalledWith('copy1', { scope: 'series', silent: true, keep: false });
  });
});
