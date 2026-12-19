/**
 * @file blockKeys.test.ts
 * @description The keys that move and resize a focused event: Alt and the arrows in the hours grid, in the all-day row, in Month and in Lanes, and that other presses are left alone.
 */
import { describe, expect, it } from 'vitest';
import { blockKeyAction, type KeyLike } from './blockKeys';

const press = (key: string, over: Partial<KeyLike> = {}): KeyLike => ({ key, altKey: true, shiftKey: false, ctrlKey: false, metaKey: false, ...over });

describe('the keys of a block in the hours grid', () => {
  it('moves by 15 minutes with up and down and by a day with left and right', () => {
    expect(blockKeyAction(press('ArrowUp'), 'time')).toEqual({ kind: 'move', days: 0, steps: -1 });
    expect(blockKeyAction(press('ArrowDown'), 'time')).toEqual({ kind: 'move', days: 0, steps: 1 });
    expect(blockKeyAction(press('ArrowLeft'), 'time')).toEqual({ kind: 'move', days: -1, steps: 0 });
    expect(blockKeyAction(press('ArrowRight'), 'time')).toEqual({ kind: 'move', days: 1, steps: 0 });
  });
  it('changes the end with Shift and up or down', () => {
    expect(blockKeyAction(press('ArrowDown', { shiftKey: true }), 'time')).toEqual({ kind: 'end', days: 0, steps: 1 });
    expect(blockKeyAction(press('ArrowRight', { shiftKey: true }), 'time')).toBeNull();
  });
});

describe('the keys of a chip', () => {
  it('moves by a day in Lanes and the all-day row, by a week up and down in Month', () => {
    expect(blockKeyAction(press('ArrowRight'), 'day')).toEqual({ kind: 'move', days: 1, steps: 0 });
    expect(blockKeyAction(press('ArrowDown'), 'day')).toBeNull();
    expect(blockKeyAction(press('ArrowUp'), 'week')).toEqual({ kind: 'move', days: -7, steps: 0 });
  });
  it('changes the last day with Shift and left or right', () => {
    expect(blockKeyAction(press('ArrowRight', { shiftKey: true }), 'day')).toEqual({ kind: 'end', days: 1, steps: 0 });
  });
});

describe('other presses', () => {
  it('are left alone: arrows without Alt, with Ctrl or Meta, and other keys', () => {
    expect(blockKeyAction(press('ArrowUp', { altKey: false }), 'time')).toBeNull();
    expect(blockKeyAction(press('ArrowUp', { ctrlKey: true }), 'time')).toBeNull();
    expect(blockKeyAction(press('ArrowUp', { metaKey: true }), 'time')).toBeNull();
    expect(blockKeyAction(press('a'), 'time')).toBeNull();
  });
});
