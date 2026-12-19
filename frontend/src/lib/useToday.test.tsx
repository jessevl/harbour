/**
 * @file useToday.test.tsx
 * @description One date per zone and per minute is shared by every component that asks, and it moves on when the minute turns across midnight.
 */
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as dates from '@/lib/calendarDates';
import { useHouseholdStore } from '@/stores/householdStore';
import { useToday } from './useToday';

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-11-09T22:59:30Z'));
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [] } });
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('useToday', () => {
  it('computes the date once for many readers in a minute', () => {
    const spy = vi.spyOn(dates, 'nowIn');
    const readers = Array.from({ length: 50 }, () => renderHook(() => useToday()));
    expect(readers.every((r) => r.result.current === '2026-11-09')).toBe(true);
    expect(spy).toHaveBeenCalledTimes(1);
  });

  it('moves on at midnight in the household zone, within a minute', () => {
    const { result } = renderHook(() => useToday());
    expect(result.current).toBe('2026-11-09');
    act(() => {
      vi.advanceTimersByTime(60_000);
    });
    expect(result.current).toBe('2026-11-10');
  });
});
