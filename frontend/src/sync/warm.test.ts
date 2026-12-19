/**
 * @file warm.test.ts
 * @description What the device is filled with before it goes offline: this week and the four after it, one window each from the household's first day of the week, and the month view around today.
 */
import { describe, expect, it } from 'vitest';
import { warmWindows } from './warm';

describe('warmWindows', () => {
  it('lists five weeks from this Monday and the month grid', () => {
    const specs = warmWindows('2026-11-11', 'Europe/Amsterdam', 1);
    expect(specs.slice(0, 5).map((s) => [s.from, s.to])).toEqual([
      ['2026-11-09', '2026-11-16'],
      ['2026-11-16', '2026-11-23'],
      ['2026-11-23', '2026-11-30'],
      ['2026-11-30', '2026-12-07'],
      ['2026-12-07', '2026-12-14'],
    ]);
    expect(specs).toHaveLength(6);
    expect(specs[5]).toMatchObject({ from: '2026-10-26', to: '2026-12-07', tz: 'Europe/Amsterdam' });
  });

  it('starts the weeks on Sunday when the household does, so they are the windows the calendar asks for', () => {
    const specs = warmWindows('2026-11-11', 'Europe/Amsterdam', 0);
    expect(specs.slice(0, 2).map((s) => s.from)).toEqual(['2026-11-08', '2026-11-15']);
    expect(specs[5]).toMatchObject({ from: '2026-11-01', to: '2026-12-13' });
  });
});
