/**
 * @file messageMeasure.test.ts
 * @description readMeasure: the height and the needed width from the measure script's message, clamped; anything else is ignored.
 */
import { describe, expect, it } from 'vitest';
import { readMeasure } from './messageMeasure';

describe('readMeasure', () => {
  it('reads the height and the width a wide mail needs', () => {
    expect(readMeasure({ harbourMailHeight: 812.4, harbourMailWidth: 411.6 })).toEqual({ px: 812, width: 412 });
  });

  it('treats a missing or odd width as fitting', () => {
    expect(readMeasure({ harbourMailHeight: 300 })).toEqual({ px: 300, width: 0 });
    expect(readMeasure({ harbourMailHeight: 300, harbourMailWidth: 'wide' })).toEqual({ px: 300, width: 0 });
    expect(readMeasure({ harbourMailHeight: 300, harbourMailWidth: -5 })).toEqual({ px: 300, width: 0 });
  });

  it('clamps both', () => {
    expect(readMeasure({ harbourMailHeight: 1e9, harbourMailWidth: 1e9 })).toEqual({ px: 40000, width: 4000 });
    expect(readMeasure({ harbourMailHeight: 0 })).toEqual({ px: 1, width: 0 });
  });

  it('ignores other messages', () => {
    expect(readMeasure(null)).toBeNull();
    expect(readMeasure({ harbourMailHeight: Number.NaN })).toBeNull();
    expect(readMeasure('hello')).toBeNull();
  });
});
