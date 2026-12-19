/**
 * @file calendarImportApi.test.ts
 * @description The import preview is read into the pick list's event shape (upcoming and past apart, the counts left out), anything else is an empty file, and Undo sends only the events the import made.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { pb } from './client';
import { parsePreview, undoCalendarImport } from './calendarImportApi';

vi.mock('./client', () => ({ pb: { send: vi.fn(async () => undefined) } }));

beforeEach(() => vi.mocked(pb.send).mockClear());

describe('parsePreview', () => {
  it('reads the events, the past ones and the counts', () => {
    const p = parsePreview({
      name: 'VV Parkland',
      events: [{ uid: 't', summary: 'Training', start: { dateTime: '2026-11-11T16:45:00', tzid: 'Europe/Amsterdam' }, end: null, allDay: false, location: 'Sportpark', rrule: 'FREQ=WEEKLY', known: true }],
      past: [{ uid: 'k', summary: 'Kick-off', start: { date: '2026-09-01' }, allDay: true, location: '', rrule: null, known: false }],
      leftOut: 4,
      pastLeftOut: 1,
    });
    expect(p.name).toBe('VV Parkland');
    expect(p.events).toEqual([{ uid: 't', summary: 'Training', start: '2026-11-11T16:45:00', end: null, allDay: false, location: 'Sportpark', rrule: 'FREQ=WEEKLY', known: true }]);
    expect(p.past.map((e) => e.uid)).toEqual(['k']);
    expect([p.leftOut, p.pastLeftOut]).toEqual([4, 1]);
  });

  it('makes nothing of something else', () => {
    expect(parsePreview('nope')).toEqual({ name: '', events: [], past: [], leftOut: 0, pastLeftOut: 0 });
  });
});

describe('undoCalendarImport', () => {
  it('sends the events it made, and nothing when it only updated', async () => {
    await undoCalendarImport([{ id: 'a', etag: '1', collection: 'c', created: true }, { id: 'b', etag: '2', collection: 'c', created: false }]);
    expect(pb.send).toHaveBeenCalledWith('/api/calendar/import/undo', { method: 'POST', body: { objects: [{ id: 'a', etag: '1' }] } });
    vi.mocked(pb.send).mockClear();
    await undoCalendarImport([{ id: 'b', etag: '2', collection: 'c', created: false }]);
    expect(pb.send).not.toHaveBeenCalled();
  });
});
