/**
 * @file useServerBanner.ts
 * @description Whether the stage banner shows, and its words. Two cases: Harbour's own server does not answer while the browser's network is up (any width), and the phone has no network at all ("Offline · changes are kept": on a phone the banner is the one place that says so, since the buoy hides in the tools pill; a desktop's buoy says it quietly).
 * Used by: the app shell's stage, ServerBanner.
 */
import { useSyncStore } from '@/stores/syncStore';

export const SERVER_BANNER_TEXT = 'Harbour is not reachable. Changes are kept and sent when it is back.';
export const OFFLINE_BANNER_TEXT = 'Offline · changes are kept';

export function useServerBannerVisible(phone = false): boolean {
  return useSyncStore((s) => (s.isOnline ? s.backendDown : phone));
}

/** The banner's words for the current state. */
export function useServerBannerText(): string {
  return useSyncStore((s) => (s.isOnline ? SERVER_BANNER_TEXT : OFFLINE_BANNER_TEXT));
}
