/**
 * @file settingsSearch.ts
 * @description The searchable index of Settings: every setting row with the page it lives in and a few keywords, and the pure filter behind the search box. Kept apart from the UI so the matching is unit tested.
 *
 * Used by: the Settings pane and the phone's Settings list (their search box).
 */
import { searchSettings as searchFrom, type SettingEntry as KitEntry } from '@frameer/settings';
import type { SettingsSection } from './settingsSections';

export type SettingEntry = KitEntry<SettingsSection>;

export const SETTING_ENTRIES: readonly SettingEntry[] = [
  { section: 'account', label: 'Name', keywords: 'profile me rename' },
  { section: 'account', label: 'Initial', keywords: 'profile avatar letter' },
  { section: 'account', label: 'Colour', keywords: 'profile color hue avatar' },
  { section: 'appearance', label: 'Theme', keywords: 'light dark system match colors mode' },
  { section: 'appearance', label: 'Density', keywords: 'comfortable compact spacing tight' },
  { section: 'notifications', label: 'Notifications', keywords: 'push notify alert this device iphone' },
  { section: 'notifications', label: 'New mail notices', keywords: 'push mail sender subject preview' },
  { section: 'notifications', label: 'Event reminders', keywords: 'push reminder alarm' },
  { section: 'notifications', label: 'Care questions', keywords: 'push care ask check-in' },
  { section: 'shortcuts', label: 'Keyboard shortcuts', keywords: 'keys hotkeys bindings' },
  { section: 'mail-accounts', label: 'Mail accounts', keywords: 'imap smtp jmap gmail outlook provider home mailbox add remove' },
  { section: 'mail-accounts', label: 'Signature', keywords: 'mail sign-off' },
  { section: 'mail-accounts', label: 'Addresses you send from', keywords: 'alias identity from' },
  { section: 'mail-accounts', label: 'Mail links', keywords: 'mailto handler browser' },
  { section: 'mail-accounts', label: 'Mail on this device', keywords: 'offline cache empty' },
  { section: 'mail-list', label: 'Mail rows', keywords: 'density compact comfortable list' },
  { section: 'mail-list', label: 'Quick actions', keywords: 'hover swipe archive delete snooze' },
  { section: 'mail-list', label: 'Sender logos', keywords: 'logo picture avatar icon company shop favicon' },
  { section: 'calendars', label: 'Personal calendar', keywords: 'own calendar' },
  { section: 'calendars', label: 'Work feed', keywords: 'office outlook ics busy private calendar' },
  { section: 'calendars', label: 'Calendars from links', keywords: 'subscribe ics webcal feed school club holiday url' },
  { section: 'calendars', label: 'Import a calendar file', keywords: 'ics import upload' },
  { section: 'sharing', label: 'Who sees what', keywords: 'visibility private busy titles everything hidden sitter' },
  { section: 'week', label: 'First day of the week', keywords: 'monday sunday week start' },
  { section: 'week', label: 'Public holidays', keywords: 'country holidays' },
  { section: 'week', label: 'School terms', keywords: 'term calendar school holidays' },
  { section: 'week', label: 'Dinner time', keywords: 'meals dinner' },
  { section: 'people', label: 'People', keywords: 'household family kids adults members admin roles' },
  { section: 'people', label: 'Add a person', keywords: 'new kid adult member admin birth date group invite' },
  { section: 'people', label: 'Household name', keywords: 'family name' },
  { section: 'people', label: 'Time zone', keywords: 'zone household' },
  { section: 'care-plan', label: 'Care plan', keywords: 'usual week school daycare handoff drop-off pick-up' },
  { section: 'care-plan', label: 'Places', keywords: 'school daycare hours closed' },
  { section: 'care-plan', label: 'Family who help and away days', keywords: 'oma sitter contacts holiday away' },
  { section: 'connectors', label: 'Connected accounts', keywords: 'microsoft google icloud caldav sign in connect' },
  { section: 'connectors', label: 'Client IDs', keywords: 'microsoft google app secret admin' },
  { section: 'devices', label: 'Device passwords', keywords: 'phone tablet caldav carddav qr thunderbird davx' },
  { section: 'devices', label: 'Drift address', keywords: 'drift tasks' },
  { section: 'security', label: 'Password', keywords: 'change sign in two-step' },
  { section: 'security', label: 'Signed-in browsers', keywords: 'sessions sign out everywhere' },
  { section: 'storage', label: 'Where things live', keywords: 'storage disk space connected' },
  { section: 'storage', label: 'Mail cache', keywords: 'storage disk size empty' },
  { section: 'backups', label: 'Backups', keywords: 'restore export secret key nightly download' },
  { section: 'compass', label: 'Compass', keywords: 'ai model token address test' },
  { section: 'compass', label: 'AI features', keywords: 'ai gist quick replies recipe meals updates events' },
];

/** The entries matching every word of `query` in their label, page name or keywords (Frameer's `searchSettings`); an empty query matches nothing. */
export function searchSettings(query: string, sectionLabels: Record<SettingsSection, string>, entries: readonly SettingEntry[] = SETTING_ENTRIES): SettingEntry[] {
  return searchFrom(query, sectionLabels, entries);
}
