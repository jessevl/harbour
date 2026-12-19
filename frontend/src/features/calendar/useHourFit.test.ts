/**
 * @file useHourFit.test.ts
 * @description The grid's opening margin leaves its foot between two hour labels, whatever the window's height.
 */
import { describe, expect, it } from 'vitest';
import { openingMargin } from './useHourFit';

/** The share of the next hour's label line that shows at the foot: it must not land where the label (3 px under its line, 14 px tall) is half cut. */
function footCut(free: number, hourPx: number): boolean {
  const margin = openingMargin(free, hourPx);
  const below = (free - margin) % hourPx; // px of the last, partial hour that show
  return below > 3 && below < 20;
}

describe('openingMargin', () => {
  it('never leaves a half-cut hour label at the foot, for any window height', () => {
    for (let hourPx = 44; hourPx <= 52; hourPx += 1) {
      for (let free = 12 * hourPx + 34; free < 12 * hourPx + 400; free += 1) expect(footCut(free, hourPx), `free ${free}, hour ${hourPx}`).toBe(false);
    }
  });
  it('stays near 12 px so 07:00 sits close under the all-day row', () => {
    for (let free = 12 * 52 + 34; free < 12 * 52 + 200; free += 1) {
      const margin = openingMargin(free, 52);
      expect(margin).toBeGreaterThanOrEqual(4);
      expect(margin).toBeLessThanOrEqual(30);
    }
  });
});
