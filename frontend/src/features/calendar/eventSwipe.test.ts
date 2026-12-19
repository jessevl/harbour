/**
 * @file eventSwipe.test.ts
 * @description Swipes follow the event's menu: delete on the left, Take it or Give on a handoff, nothing for a read-only event.
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import type { ContextMenuItem } from '@frameer/components';
import { eventSwipes } from './eventSwipe';

const item = (id: string, onClick = vi.fn(), children?: ContextMenuItem[]): ContextMenuItem => ({ id, label: id, onClick, ...(children ? { children } : {}) });

describe('eventSwipes', () => {
  it('has none for a read-only event', () => {
    expect(eventSwipes([item('open')], vi.fn())).toEqual({});
  });

  it('deletes a single event on the left', () => {
    const del = vi.fn();
    const swipes = eventSwipes([item('open'), item('for'), item('delete', del)], vi.fn());
    swipes.end?.onAct();
    expect(del).toHaveBeenCalled();
    expect(swipes.start).toBeUndefined();
  });

  it('deletes only this occurrence of a repeating event', () => {
    const one = vi.fn();
    const series = vi.fn();
    const swipes = eventSwipes([item('delete', vi.fn(), [item('delete-occurrence', one), item('delete-series', series)])], vi.fn());
    swipes.end?.onAct();
    expect(one).toHaveBeenCalled();
    expect(series).not.toHaveBeenCalled();
  });

  it('takes a handoff that is not mine, and gives one that is', () => {
    const me = vi.fn();
    expect(eventSwipes([item('who'), item('me', me)], vi.fn()).start?.label).toBe('Take it');
    const menu = vi.fn();
    const mine = eventSwipes([item('who')], menu);
    expect(mine.start?.label).toBe('Give');
    mine.start?.onAct();
    expect(menu).toHaveBeenCalled();
  });
});
