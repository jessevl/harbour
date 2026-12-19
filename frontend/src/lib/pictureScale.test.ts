/**
 * @file pictureScale.test.ts
 * @description The rules that make a picture fit a mail: the longest side, the format a picture is written in.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { fitWithin, pictureFormat, sizeToInsert } from './pictureScale';

describe('fitWithin', () => {
  it('leaves a picture that fits', () => {
    expect(fitWithin(1200, 800)).toEqual({ width: 1200, height: 800 });
    expect(fitWithin(2000, 1000)).toEqual({ width: 2000, height: 1000 });
  });
  it('brings the longest side to 2000 and keeps the ratio', () => {
    expect(fitWithin(4000, 3000)).toEqual({ width: 2000, height: 1500 });
    expect(fitWithin(3024, 4032)).toEqual({ width: 1500, height: 2000 });
    expect(fitWithin(10000, 1)).toEqual({ width: 2000, height: 1 });
  });
});

describe('pictureFormat', () => {
  it('keeps a screenshot a PNG and turns photos into JPEGs', () => {
    expect(pictureFormat('image/png', 800_000)).toBe('png');
    expect(pictureFormat('image/png', 3_000_000)).toBe('jpeg');
    expect(pictureFormat('image/jpeg', 8_000_000)).toBe('jpeg');
    expect(pictureFormat('image/webp', 100_000)).toBe('jpeg');
  });
  it('never redraws a GIF', () => {
    expect(pictureFormat('image/gif', 5_000_000)).toBe('keep');
  });
});

describe('sizeToInsert', () => {
  it('keeps the usual size for a picture as wide as it, or wider', () => {
    expect(sizeToInsert(400, 400, 'medium')).toBe('medium');
    expect(sizeToInsert(1600, 400, 'medium')).toBe('medium');
  });
  it('keeps the own size of a picture narrower than the usual one (no stretching)', () => {
    expect(sizeToInsert(300, 400, 'medium')).toBe('natural');
    expect(sizeToInsert(120, 200, 'small')).toBe('natural');
  });
  it('keeps the usual size when the width is unknown', () => {
    expect(sizeToInsert(0, 400, 'medium')).toBe('medium');
  });
});
