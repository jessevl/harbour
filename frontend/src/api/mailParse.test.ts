/**
 * @file mailParse.test.ts
 * @description An invite finding is read as docs/api/mail.md gives it (`title`, `start`, `end` as wall-clock strings, `organizer` as an address), so its card says the event's title and time instead of "An invitation".
 */
import { describe, expect, it } from 'vitest';
import { parseFinding } from './mailParse';

const invite = (fields: Record<string, unknown>) => parseFinding({ id: 'f1', kind: 'invite', state: 'offered', invite: { method: 'REQUEST', uid: 'u1', organizer: 'ilse@organizer.example', ...fields } });

describe('parseFinding: invite', () => {
  it('reads the title, the times and the organizer the server sends', () => {
    const f = invite({ title: 'Coffee with Ilse', start: '2027-03-10T15:00:00', end: '2027-03-10T16:00:00' });
    expect(f.invite?.organizer).toEqual({ name: '', address: 'ilse@organizer.example' });
    expect(f.invite?.event).toMatchObject({ summary: 'Coffee with Ilse', start: { dateTime: '2027-03-10T15:00:00' }, end: { dateTime: '2027-03-10T16:00:00' }, allDay: false });
  });

  it('takes a bare date as all day and a missing end as none', () => {
    const f = invite({ title: 'Open day', start: '2027-04-02', end: null });
    expect(f.invite?.event).toMatchObject({ summary: 'Open day', allDay: true, end: null });
  });

  it('has no event without a start, and a CANCEL stays a CANCEL', () => {
    expect(invite({ title: 'x' }).invite?.event).toBeNull();
    expect(parseFinding({ kind: 'invite', invite: { method: 'CANCEL', title: 'x', start: '2027-01-01' } }).invite?.method).toBe('CANCEL');
  });
});

describe('parseFinding: result', () => {
  it('keeps an invitation\'s answer, so the card says Accepted and not Replied', () => {
    const f = parseFinding({ kind: 'invite', state: 'accepted', result: { kind: 'invite', objects: [{ collection: 'c', id: 'o' }], answer: 'accepted' } });
    expect(f.result?.answer).toBe('accepted');
    expect(parseFinding({ kind: 'invite', result: { kind: 'invite', objects: [] } }).result?.answer).toBeUndefined();
  });
});
