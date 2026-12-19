/**
 * @file settingsSearch.test.ts
 * @description Tests the settings search filter: empty query, label, keyword and page matches, and all-words matching.
 */
import { describe, expect, it } from 'vitest';
import { SETTINGS_LABELS } from './settingsSections';
import { SETTING_ENTRIES, searchSettings } from './settingsSearch';

describe('searchSettings', () => {
  it('matches nothing for an empty query', () => {
    expect(searchSettings('  ', SETTINGS_LABELS)).toEqual([]);
  });

  it('finds a row by its keywords', () => {
    expect(searchSettings('dark', SETTINGS_LABELS).map((e) => e.label)).toEqual(['Theme']);
  });

  it('finds every row of a page by the page name', () => {
    expect(searchSettings('appearance', SETTINGS_LABELS).map((e) => e.label)).toEqual(['Theme', 'Density']);
  });

  it('requires every word to match', () => {
    expect(searchSettings('compact density', SETTINGS_LABELS).map((e) => e.label)).toEqual(['Density', 'Mail rows']);
    expect(searchSettings('compact zebra', SETTINGS_LABELS)).toEqual([]);
  });

  it('finds the people page by what an admin looks for', () => {
    expect(searchSettings('invite', SETTINGS_LABELS).map((e) => e.section)).toContain('people');
  });

  it('finds what moved by its new home: the zone on People, dinner on Week and holidays, the password on Sign-in', () => {
    expect(searchSettings('time zone', SETTINGS_LABELS).map((e) => e.section)).toEqual(['people']);
    expect(searchSettings('dinner', SETTINGS_LABELS).map((e) => e.section)).toEqual(['week']);
    expect(searchSettings('password', SETTINGS_LABELS).map((e) => e.section)).toEqual(['devices', 'security']);
    expect(searchSettings('daycare', SETTINGS_LABELS).map((e) => e.section)).toContain('care-plan');
  });

  it('points every entry at a page that exists, and leaves no page without an entry', () => {
    const pages = Object.keys(SETTINGS_LABELS);
    for (const entry of SETTING_ENTRIES) expect(pages).toContain(entry.section);
    for (const page of pages) expect(SETTING_ENTRIES.some((entry) => entry.section === page)).toBe(true);
  });
});
