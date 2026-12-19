/**
 * @file keyboardInset.test.ts
 * @description The keyboard's height from the visual viewport: a keyboard counts, a collapsing browser bar does not, and a scrolled visual viewport is not mistaken for one.
 */
import { describe, expect, it } from 'vitest';
import { keyboardInset } from './keyboardInset';

describe('keyboardInset', () => {
  it('is the height the visible area lost at the bottom', () => {
    expect(keyboardInset(800, 500, 0)).toBe(300);
  });
  it('ignores the browser bar changing size', () => {
    expect(keyboardInset(800, 740, 0)).toBe(0);
  });
  it('subtracts the visible area scrolled down inside the layout', () => {
    expect(keyboardInset(800, 500, 300)).toBe(0);
    expect(keyboardInset(800, 450, 100)).toBe(250);
  });
});
