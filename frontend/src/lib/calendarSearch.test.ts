/**
 * @file calendarSearch.test.ts
 * @description `/calendar?date&event`: a real day and an id are kept (an id of digits, which the router reads as a number, too), anything else is dropped; the link of an event is its start's day and its object.
 */
import { describe, expect, it } from 'vitest';
import { calendarSearch, eventHref } from './calendarSearch';

describe('calendarSearch', () => {
  it('keeps a day and an event id', () => {
    expect(calendarSearch({ date: '2026-11-10', event: 'abc123def456ghi' })).toEqual({ date: '2026-11-10', event: 'abc123def456ghi' });
    expect(calendarSearch({ event: 123456789012345 })).toEqual({ event: '123456789012345' });
  });

  it('drops what is not a day or an id', () => {
    expect(calendarSearch({ date: '10 Nov', event: 'a/b' })).toEqual({});
    expect(calendarSearch({ date: 20261110, event: { x: 1 } })).toEqual({});
  });
});

describe('eventHref', () => {
  it('links to the day of the start and the object', () => {
    expect(eventHref({ object: 'ev1', start: '2026-11-10T15:00:00+01:00' })).toBe('/calendar?date=2026-11-10&event=ev1');
  });
});

describe('calendarSearch view', () => {
  it('keeps a known view and drops the old ?q and an unknown view', () => {
    expect(calendarSearch({ view: 'agenda' })).toEqual({ view: 'agenda' });
    expect(calendarSearch({ view: 'month', date: '2026-11-10' })).toEqual({ view: 'month', date: '2026-11-10' });
    expect(calendarSearch({ view: 'month', q: 'football' })).toEqual({ view: 'month' });
    expect(calendarSearch({ view: 'decade' })).toEqual({});
  });
});
