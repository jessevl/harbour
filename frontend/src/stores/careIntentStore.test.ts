/**
 * @file careIntentStore.test.ts
 * @description The care intent: the last ask wins and clearing empties it.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { useCareIntentStore } from './careIntentStore';

describe('careIntentStore', () => {
  it('keeps the last ask until it is cleared', () => {
    const store = useCareIntentStore.getState();
    store.ask({ kind: 'sick', block: '2026-11-05/pip/0800' });
    store.ask({ kind: 'remove', rule: 'r1' });
    expect(useCareIntentStore.getState().intent).toEqual({ kind: 'remove', rule: 'r1' });
    store.clear();
    expect(useCareIntentStore.getState().intent).toBeNull();
  });
});
