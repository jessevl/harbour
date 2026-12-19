/**
 * @file paste.test.ts
 * @description Where a pasted event lands (a held slot, the selected day, the last column pressed, the day the view is on), the fields of the pasted copy (moved, same length, not repeating), the reasons Copy and Paste give, and the paste itself: one copy on the server, one patch to the target, an Undo that deletes it for good.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Instance } from '@/api/davTypes';
import type { EditFields } from './eventEdit';
import { pastedFields, pasteEvent, pasteMessage, pasteTarget, whyNoCopy, whyNoPaste, type PasteWhere } from './paste';
import { useEventClipboard } from '@/stores/eventClipboardStore';

const mocks = vi.hoisted(() => ({
  toastSuccess: vi.fn(),
  toastInfo: vi.fn(),
  queueDelete: vi.fn(() => Promise.resolve(undefined)),
  queuePatch: vi.fn(() => Promise.resolve(undefined)),
}));
vi.mock('@frameer/components', () => ({ toastSuccess: mocks.toastSuccess, toastInfo: mocks.toastInfo, toastError: vi.fn() }));
vi.mock('@/sync/dav/operations', () => ({ queueDelete: mocks.queueDelete, queuePatch: mocks.queuePatch }));
vi.mock('@/sync/dav/windows', () => ({ refetchOpenWindows: () => Promise.resolve() }));
vi.mock('@/api/calendarApi', async (original) => ({
  ...(await original<object>()),
  duplicateObject: () =>
    Promise.resolve({
      object: { id: 'copy1', master: { rrule: 'FREQ=WEEKLY' } },
      instances: [{ key: 'copy1/1', object: 'copy1', summary: 'Football', start: '2026-11-11T16:45:00', end: '2026-11-11T18:15:00', allDay: false, for: [], location: '', car: false }],
    }),
  responseStatus: () => null,
}));

const clip = { start: '2026-11-11T16:45:00', end: '2026-11-11T18:15:00', allDay: false };
const days = ['2026-11-09', '2026-11-10', '2026-11-11', '2026-11-12'];
const where = (over: Partial<PasteWhere> = {}): PasteWhere => ({ slot: null, selectedDay: null, focusDay: null, days, anchor: '2026-11-10', ...over });

describe('pasteTarget', () => {
  it('lands in a held slot first, with its start', () => {
    expect(pasteTarget(clip, where({ slot: { day: '2026-11-12', from: 9 * 60 }, selectedDay: '2026-11-09' }))).toEqual({ day: '2026-11-12', start: 540 });
    // A slot or a pressed minute that is off the 15-minute grid lands on it, as click-to-create does.
    expect(pasteTarget(clip, where({ slot: { day: '2026-11-12', from: 15 * 60 + 12 } })).start).toBe(15 * 60 + 15);
    expect(pasteTarget(clip, where({ focusDay: '2026-11-12', focusFrom: 15 * 60 + 22 })).start).toBe(15 * 60 + 15);
  });
  it('keeps the slot inside its day for the event length', () => {
    expect(pasteTarget(clip, where({ slot: { day: '2026-11-12', from: 23 * 60 } }))).toEqual({ day: '2026-11-12', start: 22 * 60 + 30 });
  });
  it('lands on the selected day, then the pressed column, then the view day, at the event time', () => {
    expect(pasteTarget(clip, where({ selectedDay: '2026-11-09', focusDay: '2026-11-12' }))).toEqual({ day: '2026-11-09', start: 16 * 60 + 45 });
    expect(pasteTarget(clip, where({ focusDay: '2026-11-12' }))).toEqual({ day: '2026-11-12', start: 16 * 60 + 45 });
    // A press on an empty spot picks its minute too.
    expect(pasteTarget(clip, where({ focusDay: '2026-11-12', focusFrom: 10 * 60 + 15 }))).toEqual({ day: '2026-11-12', start: 10 * 60 + 15 });
    expect(pasteTarget(clip, where())).toEqual({ day: '2026-11-10', start: 16 * 60 + 45 });
  });
  it('ignores a day the view does not show, and gives an all-day event no start', () => {
    expect(pasteTarget(clip, where({ focusDay: '2027-01-01', anchor: '2027-02-01' })).day).toBe('2026-11-09');
    expect(pasteTarget({ start: '2026-11-11', end: '2026-11-12', allDay: true }, where({ focusDay: '2026-11-12' }))).toEqual({ day: '2026-11-12', start: null });
  });
});

describe('pastedFields', () => {
  const copy: EditFields = { title: 'Football', day: '2026-11-11', endDay: '2026-11-11', start: '16:45', end: '18:15', forIds: [], place: '', car: false, travel: 0, notes: '', rrule: 'FREQ=WEEKLY', reminders: [] };
  it('moves a timed event keeping its length, and drops the repeat', () => {
    expect(pastedFields(copy, clip, { day: '2026-11-12', start: 540 })).toMatchObject({ day: '2026-11-12', endDay: '2026-11-12', start: '09:00', end: '10:30', rrule: '' });
  });
  it('moves an all-day event by days', () => {
    const allDay = { ...copy, start: '', end: '', endDay: '2026-11-12' };
    expect(pastedFields(allDay, { start: '2026-11-11', end: '2026-11-12', allDay: true }, { day: '2026-11-14', start: null })).toMatchObject({ day: '2026-11-14', endDay: '2026-11-15' });
  });
});

describe('the reasons', () => {
  it('says why a care event or a feed event is not copied, and who cannot paste', () => {
    expect(whyNoCopy({ plan: { children: ['n'] }, readOnly: false } as Instance)).toMatch(/care plan/);
    expect(whyNoCopy({ plan: null, readOnly: true } as Instance)).toMatch(/cannot copy/);
    expect(whyNoCopy({ plan: null, readOnly: false } as Instance)).toBeNull();
    expect(whyNoPaste('contact')).toMatch(/Only adults and kids/);
    expect(whyNoPaste('adult')).toBeNull();
  });
});

describe('pasteEvent', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useEventClipboard.getState().copy(null);
  });
  it('says so when nothing was copied or the person may not write', async () => {
    expect(await pasteEvent('adult', [], where())).toBe(false);
    expect(mocks.toastInfo).toHaveBeenCalledWith(expect.stringMatching(/Nothing to paste/));
    useEventClipboard.getState().copy({ ...clip, object: 'o1', summary: 'Football', collection: 'c1', plan: null, readOnly: false } as unknown as Instance);
    expect(await pasteEvent('contact', [], where())).toBe(false);
    expect(mocks.toastInfo).toHaveBeenLastCalledWith(expect.stringMatching(/Only adults and kids/));
    expect(mocks.queuePatch).not.toHaveBeenCalled();
  });
  it('copies on the server, moves the copy with one patch and offers Undo', async () => {
    useEventClipboard.getState().copy({ ...clip, object: 'o1', summary: 'Football', collection: 'c1', plan: null, readOnly: false } as unknown as Instance);
    expect(await pasteEvent('adult', [], where({ slot: { day: '2026-11-12', from: 540 } }))).toBe(true);
    expect(mocks.queuePatch).toHaveBeenCalledTimes(1);
    const [, patch] = mocks.queuePatch.mock.calls[0] as unknown as [string, { scope: string; to: Record<string, unknown> }];
    expect(patch.scope).toBe('series');
    expect(JSON.stringify(patch.to)).toContain('09:00');
    const undo = mocks.toastSuccess.mock.calls[0]?.[1] as () => void;
    undo();
    expect(mocks.queueDelete).toHaveBeenCalledWith('copy1', { scope: 'series', silent: true, keep: false });
  });
});

describe('pasteMessage', () => {
  it('says "this one" and that it does not repeat when the copied event repeats', () => {
    expect(pasteMessage('Football', 'Tim', true)).toBe('Pasted this one Football in Tim. It does not repeat.');
    expect(pasteMessage('Football', undefined, true)).toBe('Pasted this one Football. It does not repeat.');
  });
  it('keeps the short words for a single event', () => {
    expect(pasteMessage('Dentist', 'Jelle', false)).toBe('Pasted Dentist in Jelle');
  });
});
