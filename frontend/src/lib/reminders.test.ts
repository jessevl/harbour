/**
 * @file reminders.test.ts
 * @description The ready times of "Remind me if no reply": days from now at 07:30 in the household's zone, counted from a scheduled send when there is one.
 */
import { describe, expect, it } from 'vitest';
import { remindChoices } from './reminders';

const TZ = 'Europe/Amsterdam';

describe('remindChoices', () => {
  it('is 1 day, 3 days and 1 week at 07:30', () => {
    const c = remindChoices(new Date('2026-11-16T10:00:00Z'), TZ);
    expect(c.map((x) => [x.id, x.label, x.at])).toEqual([
      ['1d', '1 day', '2026-11-17T07:30:00+01:00'],
      ['3d', '3 days', '2026-11-19T07:30:00+01:00'],
      ['1w', '1 week', '2026-11-23T07:30:00+01:00'],
    ]);
    expect(c[0]?.words).toBe('tomorrow 07:30');
  });
  it('counts from a scheduled send', () => {
    const c = remindChoices(new Date('2026-11-16T10:00:00Z'), TZ, '2026-11-20T07:30:00+01:00');
    expect(c[0]?.at).toBe('2026-11-21T07:30:00+01:00');
  });
  it('follows the zone across a clock change', () => {
    const c = remindChoices(new Date('2026-03-27T10:00:00Z'), TZ);
    expect(c[2]?.at).toBe('2026-04-03T07:30:00+02:00');
  });
});
