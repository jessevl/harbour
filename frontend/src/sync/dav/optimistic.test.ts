/**
 * @file optimistic.test.ts
 * @description Optimistic patches: a patch takes its `from` from the object as the device holds it (waiting patches counted), or from what the panel showed when no copy is held, fields that do not move time change every cached instance of a recurring object, a time change marks the block pending, one occurrence changes alone, deletes and creates draw, and the server's `conflicts` come back through the fixture server's per-property merge.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { patch, setFixturePeople } from '@/api/fixtures/fixtureServer';
import type { PatchBody } from '@/api/davTypes';
import { offlineDb, pendingOps } from '../offlineDb';
import { applyCreate, applyDelete, applyPatch, applyQueued } from './optimistic';
import { useGuestChangeStore } from '@/stores/guestChangeStore';
import { queuePatch } from './operations';

const FOOTBALL = '0bj3ct00000f001';
const answer = () => buildH3Range(H3_DEFAULT_PEOPLE);
const football = (a: ReturnType<typeof answer>) => a.instances.find((i) => i.object === FOOTBALL);
function must<T>(value: T | undefined): T {
  if (value === undefined) throw new Error('missing');
  return value;
}

beforeEach(async () => {
  await Promise.all([offlineDb.queue.clear(), offlineDb.objects.clear()]);
});

describe('optimistic changes', () => {
  it('a title change updates the instance and the object and keeps the block in place', () => {
    const body: PatchBody = { scope: 'series', changes: { summary: { from: 'Football', to: 'Football training' } } };
    const next = applyPatch(answer(), FOOTBALL, body);
    expect(football(next)?.summary).toBe('Football training');
    expect(next.objects.find((o) => o.id === FOOTBALL)?.master.summary).toBe('Football training');
    expect(football(next)?.pending).toBeUndefined();
  });

  it('a time change shows the block as pending until the answer', () => {
    const body: PatchBody = { changes: { end: { from: null, to: { dateTime: '2026-11-11T18:30:00', tzid: 'Europe/Amsterdam' } } } };
    expect(football(applyPatch(answer(), FOOTBALL, body))?.pending).toBe(true);
  });

  it('a time change moves the block at once: an occurrence by its own new times, the series by what its start moved', () => {
    const base = answer();
    const first = must(football(base));
    const rid = (day: string) => `2026-11-${day}T16:45:00+01:00`;
    const three = { ...base, instances: [rid('04'), rid('11'), rid('18')].map((recurrenceId, i) => ({ ...first, key: `k${i}`, recurrenceId, start: recurrenceId, end: recurrenceId.replace('16:45', '18:15') })) };
    const tz = 'Europe/Amsterdam';
    const one = applyPatch(three, FOOTBALL, {
      scope: 'occurrence',
      recurrenceId: rid('11'),
      changes: { start: { from: null, to: { dateTime: '2026-11-12T10:00:00', tzid: tz } }, end: { from: null, to: { dateTime: '2026-11-12T11:30:00', tzid: tz } } },
    });
    expect(one.instances.map((i) => i.start.slice(0, 16))).toEqual(['2026-11-04T16:45', '2026-11-12T10:00', '2026-11-18T16:45']);
    expect(one.instances[1]?.end.slice(0, 16)).toBe('2026-11-12T11:30');
    expect(one.instances[1]?.start.endsWith('+01:00')).toBe(true);
    // The series keeps its own start and end when one occurrence moves.
    expect(one.objects.find((o) => o.id === FOOTBALL)?.master.start).toEqual(base.objects.find((o) => o.id === FOOTBALL)?.master.start);

    const series = applyPatch(three, FOOTBALL, {
      scope: 'series',
      recurrenceId: rid('11'),
      changes: {
        start: { from: { dateTime: '2026-11-11T16:45:00', tzid: tz }, to: { dateTime: '2026-11-12T10:00:00', tzid: tz } },
        end: { from: { dateTime: '2026-11-11T18:15:00', tzid: tz }, to: { dateTime: '2026-11-12T11:30:00', tzid: tz } },
      },
    });
    expect(series.instances.map((i) => i.start.slice(0, 16))).toEqual(['2026-11-05T10:00', '2026-11-12T10:00', '2026-11-19T10:00']);
    expect(series.instances.map((i) => i.end.slice(0, 16))).toEqual(['2026-11-05T11:30', '2026-11-12T11:30', '2026-11-19T11:30']);
    // An event that does not repeat takes the new times as they are.
    const once = applyPatch(answer(), FOOTBALL, { changes: { end: { from: null, to: { dateTime: '2026-11-11T19:00:00', tzid: tz } } } });
    expect(football(once)?.end.slice(0, 16)).toBe('2026-11-11T19:00');
  });

  it('a DATE start makes the block all-day at once, and a date-time start timed again', () => {
    const tz = 'Europe/Amsterdam';
    const timed = must(football(answer()));
    const day = timed.start.slice(0, 10);
    const toDate = applyPatch(answer(), FOOTBALL, {
      scope: 'series',
      changes: { start: { from: { dateTime: `${day}T16:45:00`, tzid: tz }, to: { date: day } }, end: { from: { dateTime: `${day}T18:15:00`, tzid: tz }, to: { date: `${day.slice(0, 8)}${String(Number(day.slice(8)) + 1).padStart(2, '0')}` } } },
    });
    const allDay = must(football(toDate));
    expect(allDay.allDay).toBe(true);
    expect(allDay.start.slice(0, 16)).toBe(`${day}T00:00`);
    const back = applyPatch(toDate, FOOTBALL, {
      scope: 'series',
      changes: { start: { from: { date: day }, to: { dateTime: `${day}T09:00:00`, tzid: tz } }, end: { from: { date: day }, to: { dateTime: `${day}T10:00:00`, tzid: tz } } },
    });
    expect(must(football(back))).toMatchObject({ allDay: false });
    expect(must(football(back)).start.slice(0, 16)).toBe(`${day}T09:00`);
  });

  it('an occurrence change leaves the other instances of the object alone', () => {
    const base = answer();
    const week2 = { ...must(football(base)), key: 'x', recurrenceId: '2026-11-18T16:45:00+01:00' };
    const both = { ...base, instances: [...base.instances, week2] };
    const recurrenceId = football(base)?.recurrenceId ?? '';
    const next = applyPatch(both, FOOTBALL, { scope: 'occurrence', recurrenceId, changes: { summary: { from: 'Football', to: 'Cup match' } } });
    expect(next.instances.filter((i) => i.object === FOOTBALL).map((i) => i.summary)).toEqual(['Cup match', 'Football']);
  });

  it('changing who an event is for recolours the block and moves its lanes, as the server will', () => {
    const body = { scope: 'series' as const, changes: { for: { from: ['tim'], to: ['tim', 'mila'] } }, preview: { hue: 'gray' as const, lanes: ['tim', 'mila'] } };
    const after = must(football(applyPatch(answer(), FOOTBALL, body)));
    expect(after).toMatchObject({ for: ['tim', 'mila'], hue: 'gray', lanes: ['tim', 'mila'] });
    // Down to nobody: the lanes and colour come from the preview, not from the empty list.
    const nobody = must(football(applyPatch(answer(), FOOTBALL, { changes: { for: { from: ['tim'], to: [] } }, preview: { hue: 'gray', lanes: ['a', 'b'] } })));
    expect(nobody).toMatchObject({ for: [], hue: 'gray', lanes: ['a', 'b'] });
  });

  it('applies the preview of a queued patch on every read, and the request body leaves it out', async () => {
    const preview = { hue: 'gray' as const, lanes: ['tim', 'mila'] };
    await queuePatch(FOOTBALL, { scope: 'series', to: { for: ['tim', 'mila'] }, preview });
    const [op] = await pendingOps();
    expect(football(applyQueued(answer(), must(op)))?.hue).toBe('gray');
  });

  it('this-and-following changes the named occurrence and the later ones, not the earlier', () => {
    const base = answer();
    const first = must(football(base));
    const rid = (day: string) => `2026-11-${day}T16:45:00+01:00`;
    const three = { ...base, instances: [rid('04'), rid('11'), rid('18')].map((recurrenceId, i) => ({ ...first, key: `k${i}`, recurrenceId })) };
    const next = applyPatch(three, FOOTBALL, { scope: 'following', recurrenceId: rid('11'), changes: { summary: { from: 'Football', to: 'Cup' } } });
    expect(next.instances.map((i) => i.summary)).toEqual(['Football', 'Cup', 'Cup']);
  });

  it('deleting an occurrence removes it; deleting the series removes the object too', () => {
    const recurrenceId = football(answer())?.recurrenceId ?? '';
    expect(football(applyDelete(answer(), FOOTBALL, { scope: 'occurrence', recurrenceId }))).toBeUndefined();
    expect(applyDelete(answer(), FOOTBALL, {}).objects.some((o) => o.id === FOOTBALL)).toBe(false);
  });

  it('a queued create shows a temporary instance inside the window and nothing outside it', () => {
    const inside = applyCreate(answer(), 'tmp-1', 'c1', { summary: 'Piano', start: { dateTime: '2026-11-12T15:00:00', tzid: 'Europe/Amsterdam' } }, ['tim'], 'purple');
    const temp = inside.instances.find((i) => i.object === 'tmp-1');
    expect(temp).toMatchObject({ summary: 'Piano', start: '2026-11-12T15:00:00+01:00', end: '2026-11-12T16:00:00+01:00', pending: true });
    const outside = applyCreate(answer(), 'tmp-2', 'c1', { summary: 'Later', start: { dateTime: '2026-12-12T15:00:00', tzid: 'Europe/Amsterdam' } }, [], 'gray');
    expect(outside.instances.some((i) => i.object === 'tmp-2')).toBe(false);
  });

  it('takes the `from` of a patch from the held object, counting patches still waiting', async () => {
    await offlineDb.objects.put(must(answer().objects.find((o) => o.id === FOOTBALL)));
    await queuePatch(FOOTBALL, { to: { summary: 'Football training' } });
    await queuePatch(FOOTBALL, { to: { summary: 'Cup match' } });
    const bodies = (await pendingOps()).map((op) => (op.body as PatchBody).changes.summary);
    expect(bodies).toEqual([
      { from: 'Football', to: 'Football training' },
      { from: 'Football training', to: 'Cup match' },
    ]);
  });

  it('takes the `from` from what the panel showed when no copy of the object is held yet', async () => {
    await queuePatch(FOOTBALL, { to: { summary: 'Cup match' }, shown: { summary: 'Football' } });
    const [op] = await pendingOps();
    expect((op?.body as PatchBody | undefined)?.changes.summary).toEqual({ from: 'Football', to: 'Cup match' });
  });

  it('takes the `from` from where the draft started, whatever the device holds now', async () => {
    await offlineDb.objects.put(must(answer().objects.find((o) => o.id === FOOTBALL)));
    await queuePatch(FOOTBALL, { to: { summary: 'Cup match' }, started: { summary: 'Football (as the panel opened)' } });
    const [op] = await pendingOps();
    expect((op?.body as PatchBody | undefined)?.changes.summary).toEqual({ from: 'Football (as the panel opened)', to: 'Cup match' });
  });

  it('prefers the held object over what was shown', async () => {
    await offlineDb.objects.put(must(answer().objects.find((o) => o.id === FOOTBALL)));
    await queuePatch(FOOTBALL, { to: { summary: 'Cup match' }, shown: { summary: 'Something stale' } });
    const [op] = await pendingOps();
    expect((op?.body as PatchBody | undefined)?.changes.summary).toEqual({ from: 'Football', to: 'Cup match' });
  });
});

describe('conflicts from the server (fixture server, per-property merge)', () => {
  it('writes the new value anyway and lists the field someone else changed since `from`', () => {
    setFixturePeople({});
    const clean = patch(FOOTBALL, { changes: { summary: { from: 'Football', to: 'Football training' } } });
    expect(clean.conflicts).toEqual([]);
    const stale = patch(FOOTBALL, { changes: { summary: { from: 'Football', to: 'Cup match' } } });
    expect(stale.conflicts).toEqual(['summary']);
    expect(stale.object.master.summary).toBe('Cup match');
  });
});

describe('a change to an event with guests', () => {
  const withGuests = async (organizer?: { email: string }) => {
    const stored = must(answer().objects.find((o) => o.id === FOOTBALL));
    await offlineDb.objects.put({ ...stored, master: { ...stored.master, attendees: [{ email: 'jelle@harbour.test' }, { email: 'koos@example.org', name: 'Koos Bakker' }], ...(organizer ? { organizer } : {}) } });
    useGuestChangeStore.setState({ waiting: {}, held: {}, asking: null });
  };

  it('asks once about a time change and never queues a mail by itself', async () => {
    await withGuests({ email: 'jelle@harbour.test' });
    await queuePatch(FOOTBALL, { scope: 'series', to: { location: 'Field 2' } });
    expect(useGuestChangeStore.getState().asking).toMatchObject({ id: FOOTBALL, names: 'Koos', emails: ['koos@example.org'] });
    expect((await pendingOps()).map((op) => op.op)).toEqual(['event.patch']);
  });

  it('stays quiet for notes, for an event nobody was invited to, and for one occurrence', async () => {
    await withGuests({ email: 'jelle@harbour.test' });
    await queuePatch(FOOTBALL, { scope: 'series', to: { description: 'bring a ball' } });
    await queuePatch(FOOTBALL, { scope: 'occurrence', recurrenceId: '2026-11-11T16:45:00+01:00', to: { location: 'Field 3' } });
    expect(useGuestChangeStore.getState().asking).toBeNull();
    await withGuests();
    await queuePatch(FOOTBALL, { scope: 'series', to: { location: 'Field 2' } });
    expect(useGuestChangeStore.getState().asking).toBeNull();
  });
});
