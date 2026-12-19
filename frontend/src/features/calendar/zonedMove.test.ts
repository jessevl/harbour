/**
 * @file zonedMove.test.ts
 * @description Moving and resizing an event that keeps its times in another zone (TZID America/New_York, shown 15:00–16:00 on the household's Amsterdam clock): the patch keeps the TZID and carries the new wall time in that zone, for a move across days, a move within a day, a resize, and a move that crosses the other zone's midnight; and the block previewed at its proposal stays one hour long.
 */
import { describe, expect, it } from 'vitest';
import type { CalObject, Instance } from '@/api/davTypes';
import { applyPatch } from '@/sync/dav/optimistic';
import { editContext, fieldsOf, patchOf } from './eventEdit';
import { daySpan, movedFields, resizedFields, withPreview } from './moveMath';

const TZ = 'Europe/Amsterdam';
const instance = { key: 'ny/1', object: 'ny', summary: 'NY call', start: '2026-12-01T15:00:00+01:00', end: '2026-12-01T16:00:00+01:00', allDay: false, for: [], location: '', car: false, recurrenceId: null } as unknown as Instance;
const object = { id: 'ny', master: { summary: 'NY call', start: { dateTime: '2026-12-01T09:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-12-01T10:00:00', tzid: 'America/New_York' } }, overrides: [] } as unknown as CalObject;
const ctx = editContext(object, TZ, 'series');
const span = daySpan(instance);
if (!span) throw new Error('the fixture is timed');

describe('a block with its own time zone', () => {
  it('moves to another day: the patch is the new wall time in New York, with the TZID kept', () => {
    const base = fieldsOf(instance);
    const { to, started } = patchOf(base, movedFields(base, span, '2026-12-03', 15 * 60), ctx);
    expect(to).toEqual({ start: { dateTime: '2026-12-03T09:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-12-03T10:00:00', tzid: 'America/New_York' } });
    expect(started).toEqual({ start: { dateTime: '2026-12-01T09:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-12-01T10:00:00', tzid: 'America/New_York' } });
  });
  it('moves within its day and keeps its length', () => {
    const base = fieldsOf(instance);
    const { to } = patchOf(base, movedFields(base, span, '2026-12-01', 17 * 60 + 15), ctx);
    expect(to).toEqual({ start: { dateTime: '2026-12-01T11:15:00', tzid: 'America/New_York' }, end: { dateTime: '2026-12-01T12:15:00', tzid: 'America/New_York' } });
  });
  it('resizes: only the end is written, in New York', () => {
    const base = fieldsOf(instance);
    const { to } = patchOf(base, resizedFields(base, 16 * 60 + 45), ctx);
    expect(to).toEqual({ end: { dateTime: '2026-12-01T10:45:00', tzid: 'America/New_York' } });
  });
  it('lands on the other zone’s previous day when it moves to the small hours here', () => {
    const base = fieldsOf(instance);
    const { to } = patchOf(base, movedFields(base, span, '2026-12-02', 2 * 60), ctx);
    expect(to).toEqual({ start: { dateTime: '2026-12-01T20:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-12-01T21:00:00', tzid: 'America/New_York' } });
  });
  it('moves a whole series by the same days, from the series’ own start', () => {
    const base = fieldsOf(instance);
    const { to } = patchOf(base, movedFields(base, span, '2026-12-03', 15 * 60), ctx);
    expect(ctx.masterStart).toEqual({ dateTime: '2026-12-01T09:00:00', tzid: 'America/New_York' });
    expect(Object.keys(to)).toEqual(['start', 'end']);
  });
  it('shows at its proposal one hour long, on the household’s clock', () => {
    const shown = withPreview([instance], { key: 'ny/1', day: '2026-12-03', from: 15 * 60, to: 16 * 60 })[0];
    expect(shown?.start).toBe('2026-12-03T15:00:00+01:00');
    expect(shown?.end).toBe('2026-12-03T16:00:00+01:00');
  });
  it('is shown at the new day and clock at once after the write (the optimistic change)', () => {
    const base = fieldsOf(instance);
    const { to, started } = patchOf(base, movedFields(base, span, '2026-12-03', 15 * 60), ctx);
    const answer = { tz: TZ, instances: [instance], objects: [object], collections: [] } as never;
    const next = applyPatch(answer, 'ny', { scope: 'series', changes: { start: { from: started.start, to: to.start }, end: { from: started.end, to: to.end } } } as never) as unknown as { instances: Instance[] };
    expect(next.instances[0]?.start).toBe('2026-12-03T15:00:00+01:00');
    expect(next.instances[0]?.end).toBe('2026-12-03T16:00:00+01:00');
  });
});

describe('a resize to the same clock time on another day', () => {
  it('writes the new end day, so the block leaves its drag state', () => {
    const base = fieldsOf(instance);
    const { to } = patchOf(base, resizedFields(base, 2 * 1440 + 16 * 60), ctx);
    expect(to).toEqual({ end: { dateTime: '2026-12-03T10:00:00', tzid: 'America/New_York' } });
    const plain = patchOf(base, resizedFields(base, 2 * 1440 + 16 * 60), editContext(undefined, TZ, 'series'));
    expect(plain.to).toEqual({ end: { dateTime: '2026-12-03T16:00:00', tzid: TZ } });
  });
});
