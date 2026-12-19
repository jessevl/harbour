/**
 * @file replacedIds.test.ts
 * @description The temporary-to-real id map: the real id is addressed, and a row and an open card keep the key they were first drawn with.
 */
import { afterEach, describe, expect, it } from 'vitest';
import { drawnId, drawnKey, liveId, noteReplaced, resetReplacedIds, selectedIn } from './replacedIds';

afterEach(resetReplacedIds);

describe('replacedIds', () => {
  it('addresses the real id and draws with the first one', () => {
    noteReplaced('tmp-1', 'real-1');
    expect(liveId('tmp-1')).toBe('real-1');
    expect(drawnId('real-1')).toBe('tmp-1');
  });

  it('leaves other ids alone', () => {
    expect(liveId('x')).toBe('x');
    expect(drawnId('x')).toBe('x');
  });

  it('keys an instance the same before and after its create is answered', () => {
    // The device draws a new event as `tmp-1/<start>`; the server's answer keys the same event `real-1`.
    const drawn = drawnKey({ object: 'tmp-1', recurrenceId: null });
    noteReplaced('tmp-1', 'real-1');
    expect(drawnKey({ object: 'real-1', recurrenceId: null })).toBe(drawn);
  });

  it('keys each occurrence of a series apart', () => {
    expect(drawnKey({ object: 's', recurrenceId: '2026-11-09T09:00:00+01:00' })).not.toBe(drawnKey({ object: 's', recurrenceId: '2026-11-10T09:00:00+01:00' }));
  });

  it('finds the selected event by its real id while the answer still draws it by the temporary one', () => {
    const drawn = { key: 'tmp-1/2026-11-12T14:00:00+01:00', object: 'tmp-1', recurrenceId: null };
    const other = { key: 'other', object: 'other', recurrenceId: null };
    expect(selectedIn([other, drawn], 'real-1')).toBeUndefined();
    noteReplaced('tmp-1', 'real-1');
    expect(selectedIn([other, drawn], 'real-1')).toBe(drawn);
    // Once the answer has the saved event, that is the one.
    const saved = { key: 'real-1', object: 'real-1', recurrenceId: null };
    expect(selectedIn([saved, other], 'real-1')).toBe(saved);
    expect(selectedIn([other], null)).toBeUndefined();
  });
});

