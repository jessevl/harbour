/**
 * @file undoLast.test.ts
 * @description Keyboard undo takes the newest toast that has an Undo, runs it and removes the toast; nothing to undo says so.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { toastInfo, toastSuccess, useToastStore } from '@frameer/components';
import { undoLast } from './undoLast';

beforeEach(() => useToastStore.setState({ toasts: [] }));

describe('undoLast', () => {
  it('undoes the newest toast with an Undo, skipping plain ones', () => {
    const first = vi.fn();
    const second = vi.fn();
    toastSuccess('Archived', first);
    toastSuccess('Snoozed', second);
    toastInfo('Saved');
    expect(undoLast()).toBe(true);
    expect(second).toHaveBeenCalledTimes(1);
    expect(first).not.toHaveBeenCalled();
    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual(['Archived', 'Saved']);
    expect(undoLast()).toBe(true);
    expect(first).toHaveBeenCalledTimes(1);
    expect(undoLast()).toBe(false);
  });
});
