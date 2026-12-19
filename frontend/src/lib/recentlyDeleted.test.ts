/**
 * @file recentlyDeleted.test.ts
 * @description The words of Recently deleted: an event's day and time in its own clock (UTC in the household's zone), all-day and repeating events, and who deleted it, from where and when, next to today.
 */
import { describe, expect, it } from 'vitest';
import { deletedLine, deletedWhen } from './recentlyDeleted';

const TZ = 'Europe/Amsterdam';

describe('deletedWhen', () => {
  it('says the day and time in the event’s own clock', () => {
    expect(deletedWhen({ start: { dateTime: '2026-11-11T16:45:00', tzid: TZ }, allDay: false, repeats: false }, TZ)).toBe('Wed 11 Nov, 16:45');
    expect(deletedWhen({ start: { dateTime: '2026-11-11T15:45:00Z' }, allDay: false, repeats: false }, TZ)).toBe('Wed 11 Nov, 16:45');
  });
  it('says all day and repeating', () => {
    expect(deletedWhen({ start: { date: '2026-11-14' }, allDay: true, repeats: false }, TZ)).toBe('Sat 14 Nov, all day');
    expect(deletedWhen({ start: { dateTime: '2026-11-11T16:45:00', tzid: TZ }, allDay: false, repeats: true }, TZ)).toBe('from Wed 11 Nov, 16:45, repeating');
    expect(deletedWhen({ allDay: false, repeats: false }, TZ)).toBe('');
  });
});

describe('deletedLine', () => {
  const names = new Map([['mila', 'Mila']]);
  it('names who, where and when', () => {
    expect(deletedLine({ deletedBy: 'me', via: 'app', deletedAt: '2026-11-13T08:12:00Z' }, names, 'me', '2026-11-13', TZ)).toBe('Deleted by you today 09:12');
    expect(deletedLine({ deletedBy: 'mila', via: 'phone', deletedAt: '2026-11-12T17:02:00Z' }, names, 'me', '2026-11-13', TZ)).toBe('Deleted by Mila on a phone yesterday 18:02');
    expect(deletedLine({ deletedBy: '', via: 'app', deletedAt: '2026-11-03T09:00:00Z' }, names, 'me', '2026-11-13', TZ)).toBe('Deleted Tue 3 Nov 10:00');
    expect(deletedLine({ deletedBy: 'gone', via: 'app', deletedAt: '2026-11-03T09:00:00Z' }, names, 'me', '2026-11-13', TZ)).toBe('Deleted Tue 3 Nov 10:00');
  });
});
