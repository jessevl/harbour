/**
 * @file sendHint.test.ts
 * @description The send hint follows the platform: the command key on Apple devices, Ctrl on the rest.
 */
import { describe, expect, it } from 'vitest';
import { sendHint } from './sendHint';

describe('sendHint', () => {
  it('reads the command key on a Mac and Ctrl elsewhere', () => {
    expect(sendHint('MacIntel')).toBe('⌘ Return to send');
    expect(sendHint('iPhone')).toBe('⌘ Return to send');
    expect(sendHint('Win32')).toBe('Ctrl+Enter to send');
    expect(sendHint('Linux x86_64')).toBe('Ctrl+Enter to send');
  });
});
