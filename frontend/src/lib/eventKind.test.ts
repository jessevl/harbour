/**
 * @file eventKind.test.ts
 * @description The three kinds: an ordinary event is yours, also a read-only one of your own work feed; a hand-off with nobody is open; another person's work meeting, anything seen only as busy, and the care plan's blocks are context.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection, Instance } from '@/api/davTypes';
import { eventKind } from './eventKind';

const instance: Pick<Instance, 'open' | 'level'> = { level: 'everything' };
const coll = (over: Partial<CalCollection>): Pick<CalCollection, 'work' | 'owner' | 'computed'> => ({ work: false, owner: 'jelle', computed: '', ...over });

describe('eventKind', () => {
  it('calls an event of your own, the family or someone you see by title yours', () => {
    expect(eventKind(instance, coll({}), 'jelle')).toBe('yours');
    expect(eventKind(instance, coll({ owner: '' }), 'jelle')).toBe('yours');
    expect(eventKind({ level: 'titles' }, coll({ owner: 'mila' }), 'jelle')).toBe('yours');
    expect(eventKind(instance, undefined, 'jelle')).toBe('yours');
  });

  it('keeps your own work calendar yours, read-only or not', () => {
    expect(eventKind(instance, coll({ work: true }), 'jelle')).toBe('yours');
  });

  it('calls an event that still needs a person open', () => {
    expect(eventKind({ ...instance, open: true }, coll({ owner: '' }), 'jelle')).toBe('open');
  });

  it('calls another person’s work meeting and anything seen only as busy context', () => {
    expect(eventKind({ level: 'titles' }, coll({ owner: 'mila', work: true }), 'jelle')).toBe('context');
    expect(eventKind({ level: 'busy' }, coll({ owner: 'mila' }), 'jelle')).toBe('context');
    expect(eventKind({ level: 'busy-place' }, undefined, 'jelle')).toBe('context');
  });

  it('calls the care plan’s blocks context and its hand-offs with nobody open', () => {
    expect(eventKind(instance, coll({ owner: '', computed: 'care' }), 'jelle')).toBe('context');
    expect(eventKind({ ...instance, open: true }, coll({ owner: '', computed: 'care' }), 'jelle')).toBe('open');
  });
});
