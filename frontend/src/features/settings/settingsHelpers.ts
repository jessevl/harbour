/**
 * @file settingsHelpers.ts
 * @description Small pure helpers of the Settings pages, kept out of the component files so fast refresh keeps working: the initials a name offers (Profile) and the icon of a connection's provider (Connected accounts, Storage).
 * Used by: ProfileSettings, ConnectorsSettings and StorageRows.
 */
import type { LineName } from '@frameer/icons/LineIcon';
import type { Connector } from '@/api/connectorsTypes';

/** The initials a name offers: its first letter, and the first letters of its first and last word ("Jelle Verbeek": J, JL), with the one in use kept. */
export function initialChoices(name: string, current: string): string[] {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const first = words[0]?.charAt(0).toUpperCase() ?? '';
  const last = words.length > 1 ? (words[words.length - 1]?.charAt(0).toUpperCase() ?? '') : '';
  return Array.from(new Set([first, last ? `${first}${last}` : '', current].filter((choice) => choice !== '')));
}

/** The icon of a connection's provider. */
export function providerLine(connector: Pick<Connector, 'provider'>): LineName {
  return connector.provider === 'microsoft' ? 'ms' : connector.provider === 'google' ? 'goog' : connector.provider === 'icloud' ? 'cloud' : 'server';
}
