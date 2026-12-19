/**
 * @file useEventDraft.test.tsx
 * @description The event panel's automatic save: text waits 600 ms after the last key, a choice is written at once, a waiting change is flushed when the panel goes away, one write carries every field changed since the last, the status moves from saving to saved and back to idle, a blank title is never written, and a write that cannot be queued says failed.
 */
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { queuePatch } from '@/sync/dav/operations';
import { SAVED_HOLD_MS, SAVE_DELAY_MS, useEventDraft } from './useEventDraft';

vi.mock('@/sync/dav/operations', () => ({ queuePatch: vi.fn(async () => undefined) }));

const range = buildH3Range(H3_DEFAULT_PEOPLE);
const instance = range.instances.find((i) => i.summary === 'Football');
if (!instance) throw new Error('Football is not in the seed week');
const inputs = { instance, object: range.objects.find((o) => o.id === instance.object), people: [], collection: undefined, tz: 'Europe/Amsterdam' };
const patch = vi.mocked(queuePatch);

beforeEach(() => {
  vi.useFakeTimers();
  patch.mockClear();
  patch.mockImplementation(async () => undefined);
});
afterEach(() => vi.useRealTimers());

const settle = () => act(async () => { await vi.advanceTimersByTimeAsync(0); });

describe('useEventDraft', () => {
  it('writes text 600 ms after the last key, in one patch', async () => {
    const { result } = renderHook(() => useEventDraft(inputs));
    act(() => result.current.type({ title: 'Cup' }));
    await act(async () => { await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS - 100); });
    act(() => result.current.type({ title: 'Cup match' }));
    expect(result.current.status).toBe('saving');
    await act(async () => { await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS - 1); });
    expect(patch).not.toHaveBeenCalled();
    await act(async () => { await vi.advanceTimersByTimeAsync(2); });
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1]).toMatchObject({ to: { summary: 'Cup match' }, started: { summary: 'Football' } });
  });

  it('writes a choice at once, with the text that was waiting', async () => {
    const { result } = renderHook(() => useEventDraft(inputs));
    act(() => result.current.type({ place: 'Home ground' }));
    act(() => result.current.choose({ car: true }));
    await settle();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1]).toMatchObject({ to: { car: true, location: 'Home ground' } });
  });

  it('flushes a waiting change when the panel goes away', async () => {
    const { result, unmount } = renderHook(() => useEventDraft(inputs));
    act(() => result.current.type({ title: 'Cup' }));
    expect(patch).not.toHaveBeenCalled();
    unmount();
    await settle();
    expect(patch).toHaveBeenCalledTimes(1);
  });

  it('shows saving, then saved for 1.5 s, then idle', async () => {
    const { result } = renderHook(() => useEventDraft(inputs));
    expect(result.current.status).toBe('idle');
    act(() => result.current.choose({ car: true }));
    await settle();
    expect(result.current.status).toBe('saved');
    await act(async () => { await vi.advanceTimersByTimeAsync(SAVED_HOLD_MS + 10); });
    expect(result.current.status).toBe('idle');
  });

  it('never writes a blank title, and says why', async () => {
    const { result } = renderHook(() => useEventDraft(inputs));
    act(() => result.current.type({ title: '  ' }));
    await act(async () => { await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS * 2); });
    expect(patch).not.toHaveBeenCalled();
    expect(result.current.problem).toMatch(/title/);
  });

  it('says failed when the write cannot be queued, and Save tries again', async () => {
    patch.mockRejectedValueOnce(new Error('disk full'));
    const { result } = renderHook(() => useEventDraft(inputs));
    act(() => result.current.choose({ car: true }));
    await settle();
    expect(result.current.status).toBe('failed');
    act(() => void result.current.flush());
    await settle();
    expect(patch).toHaveBeenCalledTimes(2);
    expect(result.current.status).toBe('saved');
  });

  it('follows a block dragged under the panel: the fields take the new times, and a waiting title does not write the old ones back', async () => {
    const { result, rerender } = renderHook((props) => useEventDraft(props), { initialProps: inputs });
    // Nothing waiting: the draft just follows.
    const moved = { ...instance, start: '2026-11-13T09:00:00+01:00', end: '2026-11-13T10:30:00+01:00' };
    rerender({ ...inputs, instance: moved });
    expect(result.current.draft).toMatchObject({ day: '2026-11-13', start: '09:00', end: '10:30' });
    expect(patch).not.toHaveBeenCalled();
    // A title waiting while the block moves again: the times follow, and only the title is written.
    act(() => result.current.type({ title: 'Cup' }));
    rerender({ ...inputs, instance: { ...instance, start: '2026-11-14T11:00:00+01:00', end: '2026-11-14T12:00:00+01:00' } });
    expect(result.current.draft).toMatchObject({ title: 'Cup', day: '2026-11-14', start: '11:00', end: '12:00' });
    await act(async () => { await vi.advanceTimersByTimeAsync(SAVE_DELAY_MS + 10); });
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1]).toMatchObject({ to: { summary: 'Cup' } });
    expect(Object.keys((patch.mock.calls[0]?.[1] as { to: object }).to)).toEqual(['summary']);
  });

  it('keeps a time the person typed in the panel that cannot be written yet when the block moves under it', () => {
    const { result, rerender } = renderHook((props) => useEventDraft(props), { initialProps: inputs });
    // An end before the start stays in the draft (with its hint) and is not written.
    act(() => result.current.choose({ end: '16:00' }));
    expect(patch).not.toHaveBeenCalled();
    rerender({ ...inputs, instance: { ...instance, start: '2026-11-13T09:00:00+01:00', end: '2026-11-13T10:30:00+01:00' } });
    expect(result.current.draft).toMatchObject({ day: '2026-11-13', start: '09:00', end: '16:00' });
  });
});
