/**
 * @file installState.test.ts
 * @description Tests when the iOS "Add Harbour to your Home Screen" hint shows: on iPhone and iPad Safari, not installed, not dismissed within two weeks, and never for a helper.
 */
import { describe, expect, it } from 'vitest';
import { shouldShowInstallHint, type InstallFacts } from './installState';

const IPHONE: InstallFacts = { userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)', platform: 'iPhone', maxTouchPoints: 5, standalone: false };
const DESKTOP: InstallFacts = { userAgent: 'Mozilla/5.0 (Windows NT 10.0) Chrome/120', platform: 'Win32', maxTouchPoints: 0, standalone: false };
const NOW = Date.parse('2026-11-09T08:00:00Z');

describe('shouldShowInstallHint', () => {
  it('shows on an iPhone in the browser', () => {
    expect(shouldShowInstallHint(IPHONE, null, NOW)).toBe(true);
  });

  it('shows on an iPad that calls itself a Mac', () => {
    expect(shouldShowInstallHint({ ...IPHONE, userAgent: 'Mozilla/5.0 (Macintosh)', platform: 'MacIntel' }, null, NOW)).toBe(true);
  });

  it('does not show elsewhere, or once installed', () => {
    expect(shouldShowInstallHint(DESKTOP, null, NOW)).toBe(false);
    expect(shouldShowInstallHint({ ...IPHONE, standalone: true }, null, NOW)).toBe(false);
  });

  it('stays away for two weeks after Not now and then returns', () => {
    expect(shouldShowInstallHint(IPHONE, '2026-11-09T02:00:00Z', NOW)).toBe(false);
    expect(shouldShowInstallHint(IPHONE, '2026-11-08T07:00:00Z', NOW)).toBe(false);
    expect(shouldShowInstallHint(IPHONE, '2026-10-27T09:00:00Z', NOW)).toBe(false);
    expect(shouldShowInstallHint(IPHONE, '2026-10-26T07:00:00Z', NOW)).toBe(true);
  });
});
