/**
 * @file forwardHeader.test.ts
 * @description The forwarded block is recognised by its marker line, and ordinary paragraphs are not.
 */
import { describe, expect, it } from 'vitest';
import { isForwardHeader } from './forwardHeader';

describe('isForwardHeader', () => {
  it('knows the marker line, with its lines after it', () => {
    expect(isForwardHeader('---------- Forwarded message ----------From: Wil')).toBe(true);
    expect(isForwardHeader('---------- Forwarded message ---------')).toBe(true);
  });
  it('is false for other text', () => {
    expect(isForwardHeader('Hi, see the forwarded message below')).toBe(false);
    expect(isForwardHeader('')).toBe(false);
  });
});
