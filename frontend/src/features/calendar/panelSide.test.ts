/**
 * @file panelSide.test.ts
 * @description The floating panel keeps clear of the event being edited, at its default width and at a width the person gave it.
 */
import { describe, expect, it } from 'vitest';
import { panelSide, sheetSpans } from './panelSide';

const { right, left } = sheetSpans(1440, 292);

describe('panelSide', () => {
  it('sits on the right when nothing is chosen or the event ends before it', () => {
    expect(panelSide(null, right, left)).toBe('right');
    expect(panelSide({ left: 380, right: 510 }, right, left)).toBe('right');
  });
  it('moves to the left when the event is in the right-hand columns', () => {
    expect(panelSide({ left: 1115, right: 1255 }, right, left)).toBe('left');
    expect(panelSide({ left: 970, right: 1110 }, right, left)).toBe('left');
  });
  it('keeps the left sheet clear of the pane', () => {
    expect(left.left).toBe(304);
    expect(panelSide({ left: 516, right: 664 }, right, left)).toBe('right');
  });
  it('stays on the right for an event too wide for the left sheet to clear', () => {
    expect(panelSide({ left: 330, right: 1400 }, right, left)).toBe('right');
  });
  it('reckons with a resized sheet: wider, it moves aside for an event it would now cover', () => {
    const wide = sheetSpans(1440, 292, 520);
    expect(wide.right.left).toBe(1440 - 12 - 520);
    expect(wide.left.right).toBe(304 + 520);
    expect(panelSide({ left: 760, right: 880 }, right, left)).toBe('right');
    expect(panelSide({ left: 760, right: 880 }, wide.right, wide.left)).toBe('right');
    expect(panelSide({ left: 860, right: 980 }, wide.right, wide.left)).toBe('left');
  });
});
