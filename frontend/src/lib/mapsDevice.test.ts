/**
 * @file mapsDevice.test.ts
 * @description The device kind for the maps link: Android, iPhone, iPad (also as a Mac with touch points), desktop.
 */
import { describe, expect, it } from 'vitest';
import { mapsDeviceOf } from './mapsDevice';

describe('mapsDeviceOf', () => {
  it('knows Android', () => {
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 8) Chrome/120', platform: 'Linux armv81', maxTouchPoints: 5 })).toBe('android');
  });
  it('knows an iPhone and an iPad that says so', () => {
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)', platform: 'iPhone', maxTouchPoints: 5 })).toBe('ios');
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (iPad; CPU OS 16_0 like Mac OS X)', platform: 'iPad', maxTouchPoints: 5 })).toBe('ios');
  });
  it('knows an iPad that reports itself as a Mac, but not a Mac', () => {
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605', platform: 'MacIntel', maxTouchPoints: 5 })).toBe('ios');
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605', platform: 'MacIntel', maxTouchPoints: 0 })).toBe('desktop');
  });
  it('is a desktop otherwise', () => {
    expect(mapsDeviceOf({ userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120', platform: 'Win32', maxTouchPoints: 0 })).toBe('desktop');
  });
});
