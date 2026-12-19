/**
 * @file eventZone.test.ts
 * @description Time-zone conversion for display and for the zone row: "15:00 New York · 21:00 here", the second gutter's hours (with the day shift), the short name of a zone, and a zone change that keeps the moment and writes it in the new zone.
 */
import { describe, expect, it } from 'vitest';
import { fieldsOf, gutterHours, patchOf, editContext, zoneName, zoneShort, zoneWords } from './eventEdit';

describe('zone words', () => {
  it('says both clocks when the event is in another zone, nothing when it is the household’s', () => {
    expect(zoneWords('2026-11-10', '21:00', 'Europe/Amsterdam', 'America/New_York')).toBe('15:00 New York · 21:00 here');
    expect(zoneWords('2026-11-10', '21:00', 'Europe/Amsterdam', 'Europe/Amsterdam')).toBeNull();
    expect(zoneName('America/Argentina/Buenos_Aires')).toBe('Buenos Aires');
  });
  it('follows summer time on the day', () => {
    expect(zoneWords('2026-07-10', '21:00', 'Europe/Amsterdam', 'America/New_York')).toBe('15:00 New York · 21:00 here');
    expect(zoneWords('2026-03-30', '10:00', 'Europe/Amsterdam', 'America/New_York')).toBe('04:00 New York · 10:00 here');
  });
});

describe('the second gutter', () => {
  it('lists 24 hours of the other zone, marking the neighbouring day', () => {
    const hours = gutterHours('2026-11-10', 'Europe/Amsterdam', 'America/New_York');
    expect(hours).toHaveLength(24);
    expect(hours[9]).toBe('03:00');
    expect(hours[21]).toBe('15:00');
    expect(hours[0]).toBe('18:00 −1');
    expect(gutterHours('2026-11-10', 'Europe/Amsterdam', 'Asia/Tokyo')[20]).toBe('04:00 +1');
  });
  it('names a zone short', () => {
    expect(zoneShort('2026-11-10', 'America/New_York')).toBe('EST');
    expect(zoneShort('2026-07-10', 'America/New_York')).toBe('EDT');
  });
});

describe('changing an event’s zone', () => {
  const instance = { summary: 'Call', start: '2026-11-10T21:00:00', end: '2026-11-10T22:00:00', allDay: false, for: [], location: '', car: false };
  it('keeps the moment and writes it in the new zone', () => {
    const base = { ...fieldsOf(instance), zone: 'Europe/Amsterdam' };
    const { to } = patchOf(base, { ...base, zone: 'America/New_York' }, editContext(undefined, 'Europe/Amsterdam', 'series'));
    expect(to).toEqual({ start: { dateTime: '2026-11-10T15:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-11-10T16:00:00', tzid: 'America/New_York' } });
  });
  it('writes nothing when the zone is the same', () => {
    const base = { ...fieldsOf(instance), zone: 'Europe/Amsterdam' };
    expect(patchOf(base, { ...base }, editContext(undefined, 'Europe/Amsterdam', 'series')).to).toEqual({});
  });
});
