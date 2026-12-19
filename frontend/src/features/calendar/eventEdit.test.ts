/**
 * @file eventEdit.test.ts
 * @description The panel's draft: what counts as a change, what blocks a save, and the one patch a save writes for an occurrence and for the whole series (times keep the event's zone; a series moves by the same days).
 */
import { describe, expect, it } from 'vitest';
import { EDIT_SCOPES, editContext, fieldsOf, inEventZone, isDirty, isRepeating, nextHalfHour, notesOf, patchOf, problemOf, reminderLabel, withTime, withoutTime, withZone, zoneRangeWords, type EditContext, type EditFields } from './eventEdit';

const instance = { summary: 'Football', start: '2026-11-11T16:45:00+01:00', end: '2026-11-11T18:15:00+01:00', allDay: false, for: ['tim'], location: 'VV Parkland', car: false };
const base = fieldsOf(instance);
const ctx = (over: Partial<EditContext> = {}): EditContext => ({ tz: 'Europe/Amsterdam', tzid: 'Europe/Amsterdam', scope: 'occurrence', ...over });
const draft = (change: Partial<EditFields>): EditFields => ({ ...base, ...change });

describe('the draft', () => {
  it('starts from the event as the blocks show it', () => {
    expect(base).toEqual({ title: 'Football', day: '2026-11-11', endDay: '2026-11-11', start: '16:45', end: '18:15', forIds: ['tim'], place: 'VV Parkland', car: false, travel: 0, notes: '', rrule: '', reminders: [] });
    expect(fieldsOf({ ...instance, allDay: true, start: '2026-11-11T00:00:00+01:00', end: '2026-11-12T00:00:00+01:00' })).toMatchObject({ start: '', end: '' });
  });

  it('is dirty only when something differs, not for spaces around the text', () => {
    expect(isDirty(base, base)).toBe(false);
    expect(isDirty(base, draft({ title: ' Football ', place: 'VV Parkland ' }))).toBe(false);
    expect(isDirty(base, draft({ car: true }))).toBe(true);
    expect(isDirty(base, draft({ forIds: ['tim', 'mila'] }))).toBe(true);
  });

  it('cannot be saved without a title or with an end before the start', () => {
    expect(problemOf(base, base)).toBeNull();
    expect(problemOf(base, draft({ title: '  ' }))).toMatch(/title/);
    expect(problemOf(base, draft({ end: '16:45' }))).toMatch(/end after/);
  });

  it('takes an end before the start that is on the next day: a night shift', () => {
    const night = draft({ start: '22:00', end: '06:00', endDay: '2026-11-12' });
    expect(problemOf(base, night)).toBeNull();
    expect(patchOf(base, night, ctx()).to.end).toEqual({ dateTime: '2026-11-12T06:00:00', tzid: 'Europe/Amsterdam' });
  });
});

describe('the patch one save writes', () => {
  it('carries every changed field and the value each started from', () => {
    const { to, started } = patchOf(base, draft({ title: 'Cup match', car: true, forIds: ['tim', 'mila'], place: '' }), ctx());
    expect(to).toEqual({ summary: 'Cup match', car: true, for: ['tim', 'mila'], location: '' });
    expect(started).toEqual({ summary: 'Football', car: false, for: ['tim'], location: 'VV Parkland' });
  });

  it('is empty when nothing changed', () => {
    expect(patchOf(base, base, ctx())).toEqual({ to: {}, started: {} });
  });

  it('writes a time change in the event’s own zone', () => {
    const { to, started } = patchOf(base, draft({ start: '17:00' }), ctx({ tzid: 'Europe/London' }));
    expect(to).toEqual({ start: { dateTime: '2026-11-11T16:00:00', tzid: 'Europe/London' } });
    expect(started).toEqual({ start: { dateTime: '2026-11-11T15:45:00', tzid: 'Europe/London' } });
    expect(inEventZone('2026-11-11', '09:00', 'Europe/Amsterdam', 'Europe/Amsterdam')).toEqual({ dateTime: '2026-11-11T09:00:00', tzid: 'Europe/Amsterdam' });
  });

  it('moves the start and the end together when the day changes', () => {
    const { to } = patchOf(base, draft({ day: '2026-11-13' }), ctx());
    expect(to).toEqual({ start: { dateTime: '2026-11-13T16:45:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-13T18:15:00', tzid: 'Europe/Amsterdam' } });
  });

  it('moves the series’ own start by the same days, not the shown occurrence’s', () => {
    const masterStart = { dateTime: '2026-10-07T16:45:00', tzid: 'Europe/Amsterdam' };
    const masterEnd = { dateTime: '2026-10-07T18:15:00', tzid: 'Europe/Amsterdam' };
    const { to, started } = patchOf(base, draft({ day: '2026-11-12', start: '17:00' }), ctx({ scope: 'series', masterStart, masterEnd }));
    expect(to.start).toEqual({ dateTime: '2026-10-08T17:00:00', tzid: 'Europe/Amsterdam' });
    expect(to.end).toEqual({ dateTime: '2026-10-08T18:15:00', tzid: 'Europe/Amsterdam' });
    expect(started).toEqual({ start: masterStart, end: masterEnd });
  });

  it('keeps an overnight event’s length when its day moves', () => {
    const night = fieldsOf({ ...instance, start: '2026-11-11T22:00:00+01:00', end: '2026-11-12T06:00:00+01:00' });
    const { to } = patchOf(night, { ...night, day: '2026-11-14' }, ctx());
    expect(to.end).toEqual({ dateTime: '2026-11-15T06:00:00', tzid: 'Europe/Amsterdam' });
  });

  it('takes the end day a draft names: a block resized to midnight, or moved across it', () => {
    const toMidnight = patchOf(base, draft({ endDay: '2026-11-12', end: '00:00' }), ctx());
    expect(toMidnight.to).toEqual({ end: { dateTime: '2026-11-12T00:00:00', tzid: 'Europe/Amsterdam' } });
    const lateMove = patchOf(base, draft({ day: '2026-11-12', endDay: '2026-11-13', start: '23:00', end: '00:30' }), ctx());
    expect(lateMove.to.start).toEqual({ dateTime: '2026-11-12T23:00:00', tzid: 'Europe/Amsterdam' });
    expect(lateMove.to.end).toEqual({ dateTime: '2026-11-13T00:30:00', tzid: 'Europe/Amsterdam' });
  });

  it('shifts the series’ own end by the extra day when a series-wide resize reaches midnight', () => {
    const masterStart = { dateTime: '2026-10-07T16:45:00', tzid: 'Europe/Amsterdam' };
    const masterEnd = { dateTime: '2026-10-07T18:15:00', tzid: 'Europe/Amsterdam' };
    const { to } = patchOf(base, draft({ endDay: '2026-11-12', end: '00:00' }), ctx({ scope: 'series', masterStart, masterEnd }));
    expect(to.end).toEqual({ dateTime: '2026-10-08T00:00:00', tzid: 'Europe/Amsterdam' });
  });
});

describe('all-day and timed, both ways', () => {
  const tz = 'Europe/Amsterdam';
  const allDay = fieldsOf({ ...instance, allDay: true, start: '2026-11-11T00:00:00+01:00', end: '2026-11-12T00:00:00+01:00' });

  it('removing the time writes a DATE start and the next day’s DATE end, started from the wall times', () => {
    const { to, started } = patchOf(base, withoutTime(base), ctx());
    expect(to).toEqual({ start: { date: '2026-11-11' }, end: { date: '2026-11-12' } });
    expect(started).toEqual({ start: { dateTime: '2026-11-11T16:45:00', tzid: tz }, end: { dateTime: '2026-11-11T18:15:00', tzid: tz } });
  });

  it('an event that ends at midnight keeps that day as its exclusive end', () => {
    const late = fieldsOf({ ...instance, start: '2026-11-11T20:00:00+01:00', end: '2026-11-12T00:00:00+01:00' });
    expect(patchOf(late, withoutTime(late), ctx()).to).toEqual({ start: { date: '2026-11-11' }, end: { date: '2026-11-12' } });
  });

  it('removing the time of an event over two days ends the day after its last', () => {
    const night = fieldsOf({ ...instance, start: '2026-11-11T22:00:00+01:00', end: '2026-11-12T06:00:00+01:00' });
    expect(patchOf(night, withoutTime(night), ctx()).to.end).toEqual({ date: '2026-11-13' });
  });

  it('a whole series goes all-day on the series’ own days', () => {
    const masterStart = { dateTime: '2026-10-07T16:45:00', tzid: 'Europe/London' };
    const masterEnd = { dateTime: '2026-10-07T18:15:00', tzid: 'Europe/London' };
    const { to, started } = patchOf(base, withoutTime(base), ctx({ scope: 'series', tzid: 'Europe/London', masterStart, masterEnd }));
    expect(to).toEqual({ start: { date: '2026-10-07' }, end: { date: '2026-10-08' } });
    expect(started).toEqual({ start: masterStart, end: masterEnd });
  });

  it('a time coming back is in the household’s zone, as the event had only dates', () => {
    const { to, started } = patchOf(allDay, { ...allDay, start: '09:30', end: '10:30', endDay: '2026-11-11' }, ctx());
    expect(to).toEqual({ start: { dateTime: '2026-11-11T09:30:00', tzid: tz }, end: { dateTime: '2026-11-11T10:30:00', tzid: tz } });
    expect(started).toEqual({ start: { date: '2026-11-11' }, end: { date: '2026-11-12' } });
  });

  it('a series gets its time back on its own first day, in the zone it was given', () => {
    const masterStart = { date: '2026-10-07' };
    const masterEnd = { date: '2026-10-08' };
    const { to, started } = patchOf(allDay, { ...allDay, day: '2026-11-12', start: '09:00', end: '10:00', endDay: '2026-11-12' }, ctx({ scope: 'series', masterStart, masterEnd }));
    expect(to.start).toEqual({ dateTime: '2026-10-08T09:00:00', tzid: tz });
    expect(to.end).toEqual({ dateTime: '2026-10-08T10:00:00', tzid: tz });
    expect(started).toEqual({ start: masterStart, end: masterEnd });
  });

  it('moving an all-day event writes DATE values again', () => {
    const { to } = patchOf(allDay, { ...allDay, day: '2026-11-13', endDay: '2026-11-14' }, ctx());
    expect(to).toEqual({ start: { date: '2026-11-13' }, end: { date: '2026-11-14' } });
    expect(patchOf(allDay, allDay, ctx())).toEqual({ to: {}, started: {} });
  });

  it('adds the next half hour and an hour, ending on the last day', () => {
    expect(nextHalfHour(9 * 60 + 10)).toBe(9 * 60 + 30);
    expect(nextHalfHour(9 * 60 + 30)).toBe(10 * 60);
    expect(nextHalfHour(23 * 60 + 40)).toBe(22 * 60 + 30);
    expect(withTime(allDay, 9 * 60 + 10)).toMatchObject({ start: '09:30', end: '10:30', endDay: '2026-11-11' });
    expect(withTime({ ...allDay, endDay: '2026-11-14' }, 8 * 60).endDay).toBe('2026-11-13');
  });

  it('checks that the new time ends after it starts, though the event was all-day', () => {
    expect(problemOf(allDay, { ...allDay, start: '10:00', end: '09:00', endDay: '2026-11-11' })).toMatch(/end after/);
    expect(problemOf(allDay, withTime(allDay, 600))).toBeNull();
  });
});

describe('the repeat', () => {
  const weekly = fieldsOf(instance, '', 'FREQ=WEEKLY;BYDAY=WE');

  it('is a change of the rule, written for the series and for this and following', () => {
    const next = { ...weekly, rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=WE;COUNT=6' };
    expect(isDirty(weekly, next)).toBe(true);
    for (const scope of ['series', 'following'] as const) {
      expect(patchOf(weekly, next, ctx({ scope }))).toEqual({ to: { rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=WE;COUNT=6' }, started: { rrule: 'FREQ=WEEKLY;BYDAY=WE' } });
    }
  });

  it('is never written to one occurrence', () => {
    expect(patchOf(weekly, { ...weekly, rrule: 'FREQ=DAILY' }, ctx({ scope: 'occurrence' }))).toEqual({ to: {}, started: {} });
  });

  it('turns an event that does not repeat into one that does, and back', () => {
    expect(patchOf(base, { ...base, rrule: 'FREQ=DAILY' }, ctx({ scope: 'series' }))).toEqual({ to: { rrule: 'FREQ=DAILY' }, started: { rrule: null } });
    expect(patchOf(weekly, { ...weekly, rrule: '' }, ctx({ scope: 'series' }))).toEqual({ to: { rrule: '' }, started: { rrule: 'FREQ=WEEKLY;BYDAY=WE' } });
  });
});

describe('notes and reminders', () => {
  const object = { master: { description: 'Bring: shorts' }, overrides: [{ recurrenceId: '2026-11-18T16:45:00+01:00', description: 'Bring: boots' }] };
  it('shows the occurrence’s own notes, else the series’', () => {
    expect(notesOf(object, null)).toBe('Bring: shorts');
    expect(notesOf(object, '2026-11-11T16:45:00+01:00')).toBe('Bring: shorts');
    expect(notesOf(object, '2026-11-18T16:45:00+01:00')).toBe('Bring: boots');
    expect(notesOf(undefined, null)).toBe('');
  });

  it('writes a notes change as the description, started from null when there were none', () => {
    expect(patchOf(base, draft({ notes: ' Bring: shorts ' }), ctx())).toEqual({ to: { description: 'Bring: shorts' }, started: { description: null } });
    const had = fieldsOf(instance, 'Bring: shorts');
    expect(patchOf(had, { ...had, notes: '' }, ctx())).toEqual({ to: { description: '' }, started: { description: 'Bring: shorts' } });
    expect(isDirty(base, draft({ notes: 'x' }))).toBe(true);
  });

  it('says a reminder’s UTC time on the household’s clock', () => {
    expect(reminderLabel('2026-11-12T19:00:00Z', 'Europe/Amsterdam')).toBe('Reminder at 20:00 on Thu 12 Nov');
    expect(reminderLabel('2026-07-12T19:00:00Z', 'Europe/Amsterdam')).toBe('Reminder at 21:00 on Sun 12 Jul');
  });
});

describe('the helpers a block shares with the panel', () => {
  it('asks only for an occurrence of a repeating event', () => {
    const repeating = { master: { rrule: 'FREQ=WEEKLY' } };
    expect(isRepeating({ recurrenceId: '2026-11-11T16:45:00+01:00' }, repeating)).toBe(true);
    expect(isRepeating({ recurrenceId: null }, repeating)).toBe(false);
    expect(isRepeating({ recurrenceId: '2026-11-11T16:45:00+01:00' }, { master: {} })).toBe(false);
    expect(isRepeating({ recurrenceId: null }, undefined)).toBe(false);
  });

  it('keeps the series’ own zone, else the household’s', () => {
    const start = { dateTime: '2026-10-07T16:45:00', tzid: 'Europe/London' };
    expect(editContext({ master: { start } }, 'Europe/Amsterdam', 'series')).toMatchObject({ tz: 'Europe/Amsterdam', tzid: 'Europe/London', scope: 'series', masterStart: start });
    expect(editContext(undefined, 'Europe/Amsterdam', 'occurrence').tzid).toBe('Europe/Amsterdam');
    expect(EDIT_SCOPES.map((o) => o.label)).toEqual(['Only this event', 'This and following', 'All events']);
  });

  it('reads a zone no browser knows (Outlook’s “Customized Time Zone”) as the household’s, so the card and panel never throw', () => {
    const ctx = editContext({ master: { start: { dateTime: '2026-12-16T14:00:00', tzid: 'Customized Time Zone' } } }, 'Europe/Amsterdam', 'series');
    expect(ctx.tzid).toBe('Europe/Amsterdam');
    expect(zoneRangeWords('2026-12-16', '14:00', '2026-12-16', '15:00', 'Europe/Amsterdam', ctx.tzid)).toBeNull();
  });
});

describe('the reminders', () => {
  const alarm = { id: 'phone-1', trigger: '-PT10M', related: 'start' as const };
  const withAlarm = fieldsOf(instance, '', '', [alarm]);

  it('are a change of the list, kept whole so another client\'s alarms are listed again with their ids', () => {
    const other = { id: 'x', trigger: '2026-11-12T07:00:00Z', related: 'start' as const };
    const next = { ...fieldsOf(instance, '', '', [alarm, other]), reminders: [{ ...alarm, trigger: '-PT30M' }, other] };
    expect(isDirty(withAlarm, next)).toBe(true);
    expect(patchOf(fieldsOf(instance, '', '', [alarm, other]), next, ctx({ scope: 'series' }))).toEqual({
      to: { reminders: [{ ...alarm, trigger: '-PT30M' }, other] },
      started: { reminders: [alarm, other] },
    });
  });

  it('are never written to one occurrence, and a draft without a change writes nothing', () => {
    expect(patchOf(withAlarm, { ...withAlarm, reminders: [] }, ctx({ scope: 'occurrence' }))).toEqual({ to: {}, started: {} });
    expect(patchOf(withAlarm, { ...withAlarm }, ctx({ scope: 'series' }))).toEqual({ to: {}, started: {} });
  });
});

describe('travel time in the patch', () => {
  it('reads the instance’s travel, and a change patches it with the value it started from', () => {
    const withTravel = fieldsOf({ ...instance, travel: 30 });
    expect(withTravel.travel).toBe(30);
    const ctx = editContext(undefined, 'Europe/Amsterdam', 'series');
    expect(patchOf(withTravel, { ...withTravel, travel: 45 }, ctx)).toEqual({ to: { travel: 45 }, started: { travel: 30 } });
    expect(patchOf(base, { ...base, travel: 15 }, ctx)).toEqual({ to: { travel: 15 }, started: { travel: 0 } });
  });
});

describe('zoneRangeWords', () => {
  it('says the range in the event zone and here, and nothing for the household zone', () => {
    expect(zoneRangeWords('2026-11-13', '15:00', '2026-11-13', '16:00', 'Europe/Amsterdam', 'America/New_York')).toBe('09:00–10:00 New York · 15:00–16:00 here');
    expect(zoneRangeWords('2026-11-13', '15:00', '2026-11-13', '16:00', 'Europe/Amsterdam', 'Europe/Amsterdam')).toBeNull();
  });
});

describe('withZone', () => {
  const tz = 'Europe/Amsterdam';
  const NY = 'America/New_York';

  it('keeps 15:00 as 15:00 and reads it in the new zone: the draft moves to 21:00 here and the range line says 15:00 New York', () => {
    const next = withZone({ day: '2026-11-13', start: '15:00', endDay: '2026-11-13', end: '16:00' }, NY, tz);
    expect(next).toEqual({ zone: NY, day: '2026-11-13', start: '21:00', endDay: '2026-11-13', end: '22:00' });
    expect(zoneRangeWords(next.day, next.start, next.endDay, next.end, tz, NY)).toBe('15:00–16:00 New York · 21:00–22:00 here');
  });

  it('keeps the wall clock of the zone the event is in now when it moves on, and back to the household zone', () => {
    // 09:00 in New York is 15:00 here; now Paris: 09:00 Paris is 09:00 here.
    const inParis = withZone({ day: '2026-11-13', start: '15:00', endDay: '2026-11-13', end: '16:00', zone: NY }, 'Europe/Paris', tz);
    expect(inParis).toMatchObject({ zone: 'Europe/Paris', start: '09:00', end: '10:00' });
    expect(withZone({ day: '2026-11-13', start: '21:00', endDay: '2026-11-13', end: '22:00', zone: NY }, tz, tz)).toMatchObject({ zone: tz, start: '15:00', end: '16:00' });
  });

  it('can move the event to another day here, and the patch writes the wall time in the new zone', () => {
    const next = withZone({ day: '2026-11-13', start: '20:00', endDay: '2026-11-13', end: '21:00' }, 'Asia/Tokyo', tz);
    // 20:00 in Tokyo is 12:00 here the same day; 20:00 Amsterdam to Tokyo is the other way round.
    expect(next).toMatchObject({ day: '2026-11-13', start: '12:00', end: '13:00' });
    const a = { ...base, day: '2026-11-13', start: '15:00', endDay: '2026-11-13', end: '16:00' };
    const patch = patchOf(a, { ...a, ...withZone(a, NY, tz) }, editContext(undefined, tz, 'series'));
    expect(patch.to).toEqual({ start: { dateTime: '2026-11-13T15:00:00', tzid: NY }, end: { dateTime: '2026-11-13T16:00:00', tzid: NY } });
    expect(patch.started).toEqual({ start: { dateTime: '2026-11-13T15:00:00', tzid: tz }, end: { dateTime: '2026-11-13T16:00:00', tzid: tz } });
  });
});
