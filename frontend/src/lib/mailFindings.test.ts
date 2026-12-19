/**
 * @file mailFindings.test.ts
 * @description What a finding row says and offers: the seed's event (new, or already in the calendar), the seed's Update ("Needs the car"), Add to Drift only when there is a Drift address, invitations, and the states after an action, with Open to the event an added finding made. And the thread's line for an event made from its mails.
 */
import { describe, expect, it } from 'vitest';
import type { Finding } from '@/api/mailTypes';
import { eventLine, findingRow, foldParts, visibleFindings, type FindingContext } from './mailFindings';

const base: Finding = { id: 'f', thread: 't', message: 'm', kind: 'event', state: 'offered', confidence: 1, evidence: 'The sentence.', event: null, invite: null, ics: null, match: null, result: null, drift: null, supersededBy: null };
const people = [{ id: 'n', name: 'Nina' }, { id: 's', name: 'Tim' }];
const sports: Finding = { ...base, id: 'ev', event: { summary: 'Sports day', start: { dateTime: '2026-11-13T09:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-13T14:30:00', tzid: 'Europe/Amsterdam' }, allDay: false, location: 'Sports park West', for: ['n'], car: false, arriveBy: '08:45', role: null } };
const ctx = (over: Partial<FindingContext> = {}): FindingContext => ({ people, findings: [sports], drift: false, ...over });

describe('findingRow', () => {
  it('says the event, where, which calendar and for whom, with Add to calendar', () => {
    const row = findingRow(sports, ctx());
    expect(row.title).toBe('Sports day · Fri 13 Nov, 09:00 to 14:30');
    expect(row.sub).toBe('Sports park West · family calendar, for Nina · be there by 08:45');
    expect(row.actions).toEqual([{ id: 'accept', label: 'Add to calendar', primary: true, enabled: true }]);
    expect(row.glyph).toBe('event');
  });

  it('shows a known event as "In the calendar" with nothing to press', () => {
    const row = findingRow({ ...sports, state: 'known' }, ctx());
    expect(row.done).toBe('In the calendar');
    expect(row.actions).toEqual([]);
  });

  it('offers Add to Drift for an event only when there is a Drift address, and says it was copied', () => {
    expect(findingRow(sports, ctx()).actions.map((a) => a.label)).toEqual(['Add to calendar']);
    expect(findingRow(sports, ctx({ drift: true })).actions.map((a) => a.label)).toEqual(['Add to calendar', 'Add to Drift']);
    const copied = { ...sports, drift: { copiedAt: 'now' } };
    expect(findingRow(copied, ctx({ drift: true })).copied).toBe(true);
    expect(findingRow(copied, ctx({ drift: true })).actions.map((a) => a.label)).toEqual(['Add to calendar']);
  });

  it('says an update that needs the car, and Update as its action', () => {
    const car: Finding = { ...base, id: 'u', event: { ...(sports.event ?? { summary: '', start: null, end: null, allDay: false, location: '', for: [], car: true, arriveBy: null, role: null }), summary: 'Football', start: { dateTime: '2026-11-18T16:45:00', tzid: 'Europe/Amsterdam' }, car: true }, match: { object: 'o', recurrenceId: null, changes: { car: true } } };
    const row = findingRow(car, ctx());
    expect(row.title).toBe('Needs the car on Wed 18 Nov');
    expect(row.glyph).toBe('car');
    expect(row.actions[0]?.label).toBe('Update');
  });

  it('shows an accepted finding with what it did and Undo', () => {
    const done = findingRow({ ...sports, state: 'accepted', result: { kind: 'event', objects: [] } }, ctx());
    expect([done.done, done.canUndo, done.actions]).toEqual(['Added to the calendar', true, []]);
  });
});

describe('visibleFindings', () => {
  it('puts an event before an invitation, whatever order the server sent', () => {
    const kinds = (['invite', 'event'] as const).map((kind) => ({ ...base, id: kind, kind }));
    expect(visibleFindings(kinds).map((f) => f.id)).toEqual(['event', 'invite']);
  });

  it('keeps offered, known and accepted ones', () => {
    const list = (['offered', 'known', 'accepted', 'dismissed', 'superseded'] as const).map((state) => ({ ...base, id: state, state }));
    expect(visibleFindings(list).map((f) => f.id)).toEqual(['offered', 'known', 'accepted']);
  });
});

describe('invitation findings', () => {
  const invite = (method: 'REQUEST' | 'CANCEL'): Finding => ({ ...base, id: 'i1', kind: 'invite', invite: { method, organizer: { name: 'Wil', address: 'wil@example.org' }, event: { summary: 'Barbecue', start: { dateTime: '2026-11-21T17:00:00', tzid: 'Europe/Amsterdam' }, end: null, allDay: false, location: '', for: [], car: false, arriveBy: null, role: null } } });
  it('offers Accept, Maybe and Decline for an invitation and Remove from calendar for a cancellation', () => {
    expect(findingRow(invite('REQUEST'), ctx()).actions.map((a) => [a.id, a.label])).toEqual([['accept', 'Accept'], ['tentative', 'Maybe'], ['declined', 'Decline']]);
    expect(findingRow(invite('CANCEL'), ctx()).actions.map((a) => [a.id, a.label])).toEqual([['accept', 'Remove from calendar']]);
  });
  it('says what was answered ("Accepted", "Maybe", "Declined"), and Removed from the calendar for a cancellation', () => {
    const answered = (answer?: string) => findingRow({ ...invite('REQUEST'), state: 'accepted', result: { kind: 'invite', objects: [], ...(answer ? { answer } : {}) } }, ctx()).done;
    expect([answered('accepted'), answered('tentative'), answered('declined')]).toEqual(['Accepted', 'Maybe', 'Declined']);
    expect(answered()).toBe('Replied');
    expect(findingRow({ ...invite('CANCEL'), state: 'accepted' }, ctx()).done).toBe('Removed from the calendar');
  });
});

describe('eventLine', () => {
  it('says the event and its day and time, or the day alone for an all-day event', () => {
    const swim = { collection: 'c', object: 'o', title: 'Swimming lesson', start: '2026-11-10T15:00:00+01:00', end: '2026-11-10T16:00:00+01:00', allDay: false };
    expect(eventLine(swim)).toBe('In the calendar: Swimming lesson, Tue 10 Nov 15:00');
    expect(eventLine({ ...swim, title: 'Sports day', start: '2026-11-13T00:00:00+01:00', allDay: true })).toBe('In the calendar: Sports day, Fri 13 Nov');
  });
});

describe('Open', () => {
  const made: Finding = { ...sports, state: 'accepted', result: { kind: 'event', objects: [{ collection: 'c', id: 'o1' }] } };
  const event = { collection: 'c', object: 'o1', title: 'Sports day', start: '2026-11-13T09:00:00+01:00', end: '2026-11-13T14:30:00+01:00', allDay: false };

  it('links an added finding to the event it made, when the thread lists it', () => {
    expect(findingRow(made, ctx({ events: [event] })).open).toBe('/calendar?date=2026-11-13&event=o1');
    expect(findingRow(made, ctx({ events: [] })).open).toBeNull();
  });

  it('is not offered before the finding is added', () => {
    expect(findingRow({ ...made, state: 'offered' }, ctx({ events: [event] })).open).toBeNull();
  });
});

describe('calendar-file findings', () => {
  const file: Finding = {
    ...base,
    id: 'ics',
    kind: 'ics',
    evidence: '',
    ics: {
      name: 'School year 2026-2027',
      events: [
        { uid: 'pe', summary: 'Parents evening', start: '2026-11-24T19:30:00', end: '2026-11-24T21:00:00', allDay: false, location: 'The hall', rrule: null, known: false },
        { uid: 'xmas', summary: 'Christmas break', start: '2026-12-19', end: '2027-01-04', allDay: true, location: '', rrule: null, known: false },
        { uid: 'gym', summary: 'Gym', start: '2026-09-02T08:30:00', end: '2026-09-02T09:30:00', allDay: false, location: '', rrule: 'FREQ=WEEKLY;BYDAY=WE', known: true },
      ],
    },
  };

  it('says the file and how many events, and offers a pick list instead of buttons', () => {
    const row = findingRow(file, ctx());
    expect(row.title).toBe('School year 2026-2027 · 3 events');
    expect(row.actions).toEqual([]);
    expect(row.ics?.map((p) => p.uid)).toEqual(['pe', 'xmas', 'gym']);
  });

  it('ticks what is not in the calendar yet and leaves the stored ones unticked', () => {
    expect(findingRow(file, ctx()).ics?.map((p) => p.checked)).toEqual([true, true, false]);
  });

  it('writes when: time range, an all-day range ending the day before its exclusive end, and a repeat', () => {
    const picks = findingRow(file, ctx()).ics ?? [];
    expect(picks[0]?.when).toBe('Tue 24 Nov, 19:30 to 21:00');
    expect(picks[1]?.when).toBe('Sat 19 Dec to Sun 3 Jan');
    expect(picks[2]?.when).toBe('Wed 2 Sep, 08:30 to 09:30, repeats');
  });

  it('has no pick list once added, and says how many events', () => {
    const added: Finding = { ...file, state: 'accepted', result: { kind: 'ics', objects: [{ collection: 'c', id: 'a' }, { collection: 'c', id: 'b' }] } };
    const row = findingRow(added, ctx());
    expect(row.ics).toBeNull();
    expect(row.done).toBe('Added 2 events to the calendar');
    expect(row.canUndo).toBe(true);
  });

  it('sorts after events and invitations', () => {
    expect(visibleFindings([file, sports]).map((f) => f.kind)).toEqual(['event', 'ics']);
  });
});

describe('foldParts', () => {
  it('says what is folded under a phone sender line, and nothing when there is nothing', () => {
    expect(foldParts({ findings: [], events: [] }, 'mail')).toEqual([]);
    expect(foldParts({ findings: [], events: [{} as never] }, 'thread')).toEqual(['In the calendar']);
  });
});
