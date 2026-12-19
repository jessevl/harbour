/**
 * @file stageKey.test.ts
 * @description A mail list and its threads share a stage key (so the list is not remounted by opening a thread or switching box); every other path keeps its own.
 */
import { describe, expect, it } from 'vitest';
import { stageKey } from './stageKey';

describe('stageKey', () => {
  it('keeps a box and its threads on one key', () => {
    expect(stageKey('/mail/inbox')).toBe(stageKey('/mail/inbox/abc123'));
    expect(stageKey('/mail/sent/xyz')).toBe(stageKey('/mail/sent'));
    expect(stageKey('/mail/sent')).toBe(stageKey('/mail/inbox'));
  });

  it('keeps a folder and its threads on one key', () => {
    expect(stageKey('/mail/folders/f1')).toBe(stageKey('/mail/folders/f1/abc'));
    expect(stageKey('/mail/folders/f1')).toBe(stageKey('/mail/folders/f2'));
  });

  it('keeps boxes and folders apart from each other and from other pages', () => {
    expect(stageKey('/mail/inbox')).not.toBe(stageKey('/mail/folders/f1'));
    expect(stageKey('/mail/compose/draft1')).toBe('/mail/compose/draft1');
    expect(stageKey('/mail/print/abc')).toBe('/mail/print/abc');
    expect(stageKey('/calendar/week/2026-11-09')).toBe('/calendar/week/2026-11-09');
  });
});
