/**
 * @file snooze.test.ts
 * @description The Snooze menu's ready times in the household's zone around 16:00, late in the evening, on a Saturday and on a Sunday, and the row's "Until" words.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { snoozeChoices, snoozeUntilLabel } from './snooze';

const TZ = 'Europe/Amsterdam';
// 5 Nov 2026 is a Thursday; the zone is UTC+1 then.
const at = (iso: string) => new Date(iso);
const ids = (now: Date) => snoozeChoices(now, TZ).map((c) => c.id);

describe('snoozeChoices', () => {
  it('offers Later today 18:00 before 16:00', () => {
    const choices = snoozeChoices(at('2026-11-05T09:00:00+01:00'), TZ);
    expect(choices.map((c) => c.id)).toEqual(['later', 'tomorrow', 'saturday', 'monday']);
    expect(choices[0]).toEqual({ id: 'later', label: 'Later today 18:00', at: '2026-11-05T18:00:00+01:00' });
    expect(choices.map((c) => c.at.slice(0, 16))).toEqual(['2026-11-05T18:00', '2026-11-06T07:30', '2026-11-07T09:00', '2026-11-09T07:30']);
  });

  it('turns it into Tonight 20:00 from 16:00 on, and drops it once 20:00 is a minute away', () => {
    expect(ids(at('2026-11-05T15:59:00+01:00'))[0]).toBe('later');
    expect(snoozeChoices(at('2026-11-05T16:00:00+01:00'), TZ)[0]).toEqual({ id: 'tonight', label: 'Tonight 20:00', at: '2026-11-05T20:00:00+01:00' });
    expect(ids(at('2026-11-05T19:58:00+01:00'))[0]).toBe('tonight');
    expect(ids(at('2026-11-05T19:59:00+01:00'))[0]).toBe('tomorrow');
  });

  it('reads the date in the household zone, not the browser', () => {
    // 23:30 UTC on Thursday is already Friday 00:30 in Amsterdam: Saturday is tomorrow, Monday is in three days.
    const choices = snoozeChoices(at('2026-11-05T23:30:00Z'), TZ);
    expect(choices.map((c) => c.at.slice(0, 16))).toEqual(['2026-11-06T18:00', '2026-11-07T07:30', '2026-11-07T09:00', '2026-11-09T07:30']);
  });

  it('leaves out Saturday on a weekend and Monday on a Sunday, where they would repeat', () => {
    expect(ids(at('2026-11-07T09:00:00+01:00'))).toEqual(['later', 'tomorrow', 'monday']);
    expect(ids(at('2026-11-08T09:00:00+01:00'))).toEqual(['later', 'tomorrow']);
    // A Monday means the Monday after.
    expect(snoozeChoices(at('2026-11-09T09:00:00+01:00'), TZ).at(-1)?.at.slice(0, 10)).toBe('2026-11-16');
  });
});

describe('snoozeUntilLabel', () => {
  it('says the time today, the weekday within the week, the date after that', () => {
    expect(snoozeUntilLabel('2026-11-05T18:00:00+01:00', '2026-11-05')).toBe('Until 18:00');
    expect(snoozeUntilLabel('2026-11-09T07:30:00+01:00', '2026-11-05')).toBe('Until Mon 07:30');
    expect(snoozeUntilLabel('2026-11-17T07:30:00+01:00', '2026-11-05')).toBe('Until Tue 17 Nov 07:30');
    expect(snoozeUntilLabel('', '2026-11-05')).toBe('');
  });
});
