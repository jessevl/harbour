/**
 * @file mapsDevice.ts
 * @description Which kind of device this is, for the link that opens a place in its own maps app: Android, an iPhone or iPad, or a desktop. iPadOS reports itself as a Mac, so a "MacIntel" platform with touch points counts as an iPad. A pure function of what the browser says; nothing is fetched.
 * Used by: `mapLink` and the event panel.
 */
export type MapsDevice = 'android' | 'ios' | 'desktop';

export interface DeviceInfo {
  userAgent: string;
  platform: string;
  maxTouchPoints: number;
}

export function mapsDeviceOf({ userAgent, platform, maxTouchPoints }: DeviceInfo): MapsDevice {
  if (/android/i.test(userAgent)) return 'android';
  if (/iphone|ipad|ipod/i.test(userAgent)) return 'ios';
  if (/^mac/i.test(platform) && maxTouchPoints > 1) return 'ios';
  return 'desktop';
}

/** This browser's device. */
export function currentMapsDevice(): MapsDevice {
  if (typeof navigator === 'undefined') return 'desktop';
  return mapsDeviceOf({ userAgent: navigator.userAgent, platform: navigator.platform, maxTouchPoints: navigator.maxTouchPoints });
}
