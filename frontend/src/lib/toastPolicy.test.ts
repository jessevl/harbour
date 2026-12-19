/**
 * @file toastPolicy.test.ts
 * @description One toast at a time (an error stays until another error replaces it), the Undo of a replaced toast still reachable by key, dates that stay in one piece, and the phone's two lines.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { toastError, toastInfo, toastSuccess, useToastStore } from '@frameer/components';
import { undoLast } from './undoLast';
import { clearRetainedUndo, installToastPolicy, keepTogether, twoLines } from './toastPolicy';

const NB = ' ';

describe('keepTogether', () => {
  it('joins a day, a date and a time', () => {
    expect(keepTogether('Added Typed sync · Wed 9 Dec 14:00')).toBe(`Added Typed sync · Wed${NB}9${NB}Dec${NB}14:00`);
    expect(keepTogether('Added Dentist · Tue 1 Dec 15:30')).toBe(`Added Dentist · Tue${NB}1${NB}Dec${NB}15:30`);
  });
  it('joins a date alone and a relative day with a time', () => {
    expect(keepTogether('Snoozed until Thu 3 Dec')).toBe(`Snoozed until Thu${NB}3${NB}Dec`);
    expect(keepTogether('Snoozed until Tomorrow 08:00')).toBe(`Snoozed until Tomorrow${NB}08:00`);
  });
  it('keeps the zone with its clock', () => {
    expect(keepTogether('Standup · Fri 13 Nov 09:00 New York · 15:00 here')).toContain(`Fri${NB}13${NB}Nov${NB}09:00 New York`);
  });
  it('leaves other words alone', () => {
    expect(keepTogether('Link copied')).toBe('Link copied');
  });
});

describe('installToastPolicy', () => {
  beforeEach(() => {
    installToastPolicy();
    useToastStore.getState().clearAll();
    clearRetainedUndo();
  });
  it('replaces the earlier toast of the same kind', () => {
    toastSuccess('Created');
    toastSuccess('Copied');
    toastSuccess('Pasted');
    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual(['Pasted']);
  });
  it('replaces a toast of another kind too: one on screen at a time', () => {
    toastSuccess('Saved');
    toastInfo('Copied');
    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual(['Copied']);
  });
  it('keeps an error until another error replaces it, and lets a new error replace anything', () => {
    toastError('Could not save');
    toastSuccess('Added');
    toastSuccess('Pasted');
    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual(['Could not save', 'Pasted']);
    toastError('Could not paste');
    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual(['Could not paste']);
  });
  it('keeps the Undo of a replaced toast for z, newest first, after the shown one', () => {
    const first = vi.fn();
    const second = vi.fn();
    const third = vi.fn();
    toastSuccess('Archived', first);
    toastSuccess('Moved', second);
    toastSuccess('Snoozed', third);
    expect(useToastStore.getState().toasts).toHaveLength(1);
    expect(undoLast()).toBe(true);
    expect(third).toHaveBeenCalledTimes(1);
    expect(undoLast()).toBe(true);
    expect(second).toHaveBeenCalledTimes(1);
    expect(undoLast()).toBe(true);
    expect(first).toHaveBeenCalledTimes(1);
    expect(undoLast()).toBe(false);
  });
  it('keeps dates whole in the stored message', () => {
    toastSuccess('Added Dentist · Tue 1 Dec 15:30');
    expect(useToastStore.getState().toasts[0]?.message).toBe(`Added Dentist · Tue${NB}1${NB}Dec${NB}15:30`);
  });
});

describe('twoLines', () => {
  it('puts the date and time under the title on a phone, with no dot left over, and keeps one line elsewhere', () => {
    expect(twoLines('Added Dentist · Tue 1 Dec 15:30', true)).toBe('Added Dentist\nTue 1 Dec 15:30');
    expect(twoLines('Added Dentist · Tue 1 Dec 15:30', false)).toBe('Added Dentist · Tue 1 Dec 15:30');
    expect(twoLines('Added Standup · Fri 13 Nov 09:00 New York · 15:00 here', true)).toBe('Added Standup\nFri 13 Nov 09:00 New York · 15:00 here');
  });
  it('leaves a message with no date alone', () => {
    expect(twoLines('Pasted Football in Your calendar', true)).toBe('Pasted Football in Your calendar');
  });
});
