/**
 * @file harbourIcons.test.ts
 * @description Harbour's line icons: registering twice is harmless, no name is one Frameer's set draws, and every registered name draws markup through Frameer's line kit with a spoken name.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { allLineNames, lineLabel, lineMarkup, type LineName } from '@frameer/icons/line';
import { HARBOUR_ICONS, registerHarbourIcons } from './harbourIcons';

describe('registerHarbourIcons', () => {
  it('is idempotent', () => {
    registerHarbourIcons();
    expect(() => registerHarbourIcons()).not.toThrow();
  });

  it('registers the rail sections, the set-up icons and the care icons', () => {
    for (const name of ['letter', 'calendar', 'contacts', 'family', 'car', 'meal', 'tablet', 'school', 'handoff', 'checkin']) {
      expect(HARBOUR_ICONS).toHaveProperty(name);
    }
  });

  it('adds only names Frameer does not draw, and uses Frameer’s shared ones', () => {
    const frameer = new Set<string>(allLineNames());
    expect(Object.keys(HARBOUR_ICONS).filter((name) => frameer.has(name))).toEqual([]);
    for (const name of ['mail', 'people', 'phone', 'smartphone', 'key', 'lock', 'shield', 'server', 'cloud', 'bell', 'pin']) expect(frameer.has(name), name).toBe(true);
  });

  it('draws markup and a name for every registered icon', () => {
    registerHarbourIcons();
    for (const name of Object.keys(HARBOUR_ICONS)) {
      const { inner } = lineMarkup(name as LineName, 'test', 24);
      expect(inner, name).toContain('<path');
      expect(lineLabel(name as LineName), name).not.toBe('');
    }
  });
});
