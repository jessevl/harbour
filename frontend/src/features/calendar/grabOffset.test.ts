/**
 * @file grabOffset.test.ts
 * @description The grab offset is module state: set when a drag starts, read when it lands, and zero again after.
 */
import { afterEach, describe, expect, it } from 'vitest';
import { grabOffset, setGrabOffset } from './grabOffset';

afterEach(() => setGrabOffset(0));

describe('grabOffset', () => {
  it('starts at the top of the block', () => {
    expect(grabOffset()).toBe(0);
  });
  it('keeps what a drag set until it is reset', () => {
    setGrabOffset(31);
    expect(grabOffset()).toBe(31);
    setGrabOffset(0);
    expect(grabOffset()).toBe(0);
  });
});
