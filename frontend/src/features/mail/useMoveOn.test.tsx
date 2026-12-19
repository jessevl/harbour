/**
 * @file useMoveOn.test.tsx
 * @description When the open thread leaves the list by the person's action, the page opens the one below (the one above at the end, never one that left with it, nothing when the list is empty); a phone goes back to its list; threads that leave while another is open change nothing.
 */
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { threadsLeave } from '@/stores/mailLeave';
import { useMoveOn } from './useMoveOn';

const rows = (...ids: string[]) => ids.map((id) => ({ id }) as ThreadRow);

describe('useMoveOn', () => {
  it('opens the next thread below the one that left, and the one above at the end', () => {
    const go = vi.fn();
    const { rerender } = renderHook(({ open }) => useMoveOn(open, true, go), { initialProps: { open: 'b' } });
    threadsLeave(['b'], rows('a', 'b', 'c'));
    expect(go).toHaveBeenLastCalledWith('c');
    rerender({ open: 'c' });
    threadsLeave(['c'], rows('a', 'c'));
    expect(go).toHaveBeenLastCalledWith('a');
  });

  it('skips threads that leave with it, and shows the list alone when none stays', () => {
    const go = vi.fn();
    renderHook(() => useMoveOn('a', true, go));
    threadsLeave(['a', 'b'], rows('a', 'b', 'c'));
    expect(go).toHaveBeenLastCalledWith('c');
    threadsLeave(['a'], rows('a'));
    expect(go).toHaveBeenLastCalledWith(null);
  });

  it('goes back to the list on a phone', () => {
    const go = vi.fn();
    renderHook(() => useMoveOn('a', false, go));
    threadsLeave(['a'], rows('a', 'b'));
    expect(go).toHaveBeenCalledWith(null);
  });

  it('does nothing when other threads leave, or nothing is open', () => {
    const go = vi.fn();
    const { rerender } = renderHook(({ open }: { open: string | null }) => useMoveOn(open, true, go), { initialProps: { open: 'a' as string | null } });
    threadsLeave(['b'], rows('a', 'b'));
    rerender({ open: null });
    threadsLeave(['a'], rows('a', 'b'));
    expect(go).not.toHaveBeenCalled();
  });

  it('stops following once the page is gone', () => {
    const go = vi.fn();
    const { unmount } = renderHook(() => useMoveOn('a', true, go));
    unmount();
    threadsLeave(['a'], rows('a', 'b'));
    expect(go).not.toHaveBeenCalled();
  });
});
