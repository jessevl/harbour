/**
 * @file calendarPrefsStore.test.ts
 * @description The device's calendar choices: the Family band starts collapsed, remembers its state, and only a real zone becomes the second gutter.
 * @vitest-environment jsdom
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { isZone, useCalendarPrefs } from './calendarPrefsStore';

beforeEach(() => {
  localStorage.clear();
  useCalendarPrefs.setState({ familyOpen: false, secondZone: '' });
});

describe('calendar prefs', () => {
  it('starts with the Family band collapsed and no second zone', () => {
    expect(useCalendarPrefs.getState()).toMatchObject({ familyOpen: false, secondZone: '' });
  });

  it('remembers the band on the device', () => {
    useCalendarPrefs.getState().setFamilyOpen(true);
    expect(JSON.parse(localStorage.getItem('harbour-calendar-prefs') ?? '{}').state.familyOpen).toBe(true);
  });

  it('keeps a real zone and drops a made-up one', () => {
    useCalendarPrefs.getState().setSecondZone('America/New_York');
    expect(useCalendarPrefs.getState().secondZone).toBe('America/New_York');
    useCalendarPrefs.getState().setSecondZone('Mars/Olympus');
    expect(useCalendarPrefs.getState().secondZone).toBe('');
    expect(isZone('')).toBe(false);
  });
});
