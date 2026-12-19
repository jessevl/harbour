/**
 * @file unsavedText.test.ts
 * @description Typed text not saved holds Harbour's navigation blocker until it is saved or the field goes.
 * @vitest-environment jsdom
 */
import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useNavigationBlockerStore } from '@frameer/stores';
import { useUnsavedText } from './unsavedText';

describe('useUnsavedText', () => {
  it('holds the blocker while the text is not saved and lets go when it is, or when the field goes', () => {
    const { rerender, unmount } = renderHook(({ dirty }) => useUnsavedText('test-field', dirty), { initialProps: { dirty: true } });
    expect(useNavigationBlockerStore.getState().dirtyComponents['test-field']).toBe(true);
    rerender({ dirty: false });
    expect(useNavigationBlockerStore.getState().dirtyComponents['test-field']).toBeFalsy();
    rerender({ dirty: true });
    unmount();
    expect(useNavigationBlockerStore.getState().dirtyComponents['test-field']).toBeFalsy();
  });
});
