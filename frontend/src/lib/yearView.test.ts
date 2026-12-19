/**
 * @file yearView.test.ts
 * @description The Year view's numbers: seven windows of at most 62 days that cover the year without a gap, events per day (multi-day events on each day, handoffs left out), the five busy levels, and the keys that move between days.
 */
import { describe, expect, it } from 'vitest';
import type { Instance } from '@/api/davTypes';
import { DEFAULT_TOGGLES } from './calendarFilter';
import { busyLevel, dayCounts, moveDay, yearMonths, yearWindows } from './yearView';

const event = (start: string, end: string, over: Partial<Instance> = {}): Instance =>
  ({ key: `${start}-${end}-${over.summary ?? ''}`, object: 'o', collection: 'c', summary: 'x', start, end, allDay: false, status: 'confirmed', lanes: [], for: [], ...over }) as unknown as Instance;

describe('yearWindows', () => {
  it('covers the year in windows of at most 62 days with no gap', () => {
    const windows = yearWindows(2026, 'Europe/Amsterdam');
    expect(windows).toHaveLength(6);
    expect(windows[0]?.from).toBe('2026-01-01');
    expect(windows.at(-1)?.to).toBe('2027-01-01');
    windows.forEach((w, i) => {
      expect(Date.parse(w.to) - Date.parse(w.from)).toBeLessThanOrEqual(62 * 86_400_000);
      if (i > 0) expect(w.from).toBe(windows[i - 1]?.to);
    });
  });
  it('gives twelve months', () => {
    expect(yearMonths(2026)).toHaveLength(12);
    expect(yearMonths(2026)[11]).toBe('2026-12-01');
  });
});

describe('dayCounts', () => {
  it('counts each day an event covers, and leaves out handoffs and cancelled events', () => {
    const counts = dayCounts(
      [
        event('2026-11-10T09:00:00', '2026-11-10T10:00:00'),
        event('2026-11-10T11:00:00', '2026-11-10T12:00:00'),
        event('2026-11-13T18:00:00', '2026-11-15T16:00:00'),
        event('2026-11-11T08:00:00', '2026-11-11T08:30:00', { handoff: 'drop' }),
        event('2026-11-12T08:00:00', '2026-11-12T09:00:00', { status: 'cancelled' }),
      ],
      [],
      DEFAULT_TOGGLES,
    );
    expect(counts.get('2026-11-10')).toBe(2);
    expect(['2026-11-13', '2026-11-14', '2026-11-15'].map((d) => counts.get(d))).toEqual([1, 1, 1]);
    expect(counts.has('2026-11-11')).toBe(false);
    expect(counts.has('2026-11-12')).toBe(false);
  });
});

describe('busyLevel', () => {
  it('has five steps', () => {
    expect([0, 1, 2, 3, 4, 5, 6, 12].map(busyLevel)).toEqual([0, 1, 2, 2, 3, 3, 4, 4]);
  });
});

describe('moveDay', () => {
  it('moves by a day with the sides and by a week with up and down', () => {
    expect(moveDay('2026-12-31', 'ArrowRight')).toBe('2027-01-01');
    expect(moveDay('2026-11-10', 'ArrowUp')).toBe('2026-11-03');
    expect(moveDay('2026-11-10', 'Enter')).toBeNull();
  });
});
