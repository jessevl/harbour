/**
 * @file securityWords.ts
 * @description The words of Settings › Security and Backups, as pure functions: a signed-in browser's name from its User-Agent ("Mac · Firefox") and its line (signed in, last seen, address), a device password's platform, and a backup's name, date and size.
 * Used by: features/settings/SignInSettings.tsx, DevicesSettings.tsx, HouseholdDevices.tsx and BackupsSettings.tsx.
 */
import type { BrowserSession } from '@/api/sessionsApi';
import type { BackupFile } from '@/api/backupsApi';
import type { DevicePlatform } from '@/api/devicesTypes';
import { sizeLabel } from './compose';
import { whenWords } from './connectors';
import { deviceLabel } from './pushSupport';

/** "Mac · Firefox"; "Unknown browser" when the User-Agent says nothing. */
export function sessionTitle(session: BrowserSession): string {
  return session.userAgent.trim() === '' ? 'Unknown browser' : deviceLabel(session.userAgent);
}

/** "Signed in 12 Nov 09:30 · Seen today 10:02 · 192.0.2.1". */
export function sessionLine(session: BrowserSession, now: Date = new Date()): string {
  const parts = [`Signed in ${whenWords(session.signedInAt, now)}`];
  if (session.current) parts.push('Here now');
  else if (session.lastSeenAt) parts.push(`Last seen ${whenWords(session.lastSeenAt, now)}`);
  if (session.ip) parts.push(session.ip);
  return parts.join(' · ');
}

const PLATFORMS: Readonly<Record<DevicePlatform, string>> = {
  ios: 'iPhone or iPad',
  macos: 'Mac',
  android: 'Android (DAVx⁵)',
  thunderbird: 'Thunderbird',
  other: 'Something else',
};

const PLATFORM_LABELS = new Map<string, string>(Object.entries(PLATFORMS));

export function platformLabel(platform: string): string {
  return PLATFORM_LABELS.get(platform) ?? platform;
}

/** "Used today 09:30" or "Not used yet" for a device password. */
export function deviceUseLine(lastSeenAt: string, now: Date = new Date()): string {
  return lastSeenAt ? `Last used ${whenWords(lastSeenAt.replace(' ', 'T'), now)}` : 'Not used yet';
}

/** "Nightly" or "Made by hand", the date and the size of a backup. */
export function backupLine(backup: BackupFile, now: Date = new Date()): string {
  return `${backup.auto ? 'Nightly' : 'Made by hand'} · ${whenWords(backup.modified, now)} · ${sizeLabel(backup.size)}`;
}
