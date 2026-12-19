/**
 * @file settingsSections.ts
 * @description The pages of Settings, in five groups a person recognises by what they hold (You, Mail, Calendar, Family, Connections and server), with the one line each page opens with, its icon (neutral everywhere: the icon tells pages apart, not colour), who sees it (Storage, Backups and Compass only admins; Week and holidays and the Care plan only adults), the old addresses that moved, and their routes (`/settings/<section>`). Light on purpose: the shell's pane, the phone's list and the breadcrumb read it, while the pages themselves are a lazy chunk.
 *
 * Used by: the Settings pane, the breadcrumb, the settings search, the settings page and the routes.
 */
import type { LineName } from '@frameer/icons/LineIcon';
import { visibleGroups as kitVisibleGroups } from '@frameer/settings/model';

export type SettingsSection =
  | 'account'
  | 'appearance'
  | 'notifications'
  | 'shortcuts'
  | 'mail-accounts'
  | 'mail-list'
  | 'calendars'
  | 'sharing'
  | 'week'
  | 'people'
  | 'care-plan'
  | 'connectors'
  | 'devices'
  | 'security'
  | 'storage'
  | 'backups'
  | 'compass';

export interface SettingsSectionDef {
  id: SettingsSection;
  label: string;
  /** The line under the page's title: a few words, never a paragraph. */
  description: string;
  line: LineName;
  /** Who else sees the page: everyone signed in when absent. */
  only?: 'adults' | 'admins';
}

/** Five groups a person recognises by what they hold: you, mail, calendar, family, and the connections and server. */
export const SETTINGS_GROUPS: ReadonlyArray<{ title: string; sections: readonly SettingsSectionDef[] }> = [
  {
    title: 'You',
    sections: [
      { id: 'account', label: 'Profile', description: 'Your name, initial and colour.', line: 'user' },
      { id: 'appearance', label: 'Appearance', description: 'Theme and density on this device.', line: 'palette' },
      { id: 'notifications', label: 'Notifications', description: 'What this device tells you.', line: 'bell' },
      { id: 'shortcuts', label: 'Keyboard', description: 'Every key Harbour answers to.', line: 'keyboard' },
    ],
  },
  {
    title: 'Mail',
    sections: [
      { id: 'mail-accounts', label: 'Mail accounts', description: 'Accounts, addresses and signatures.', line: 'mail' },
      { id: 'mail-list', label: 'Mail list', description: 'Rows, quick actions, swipes and sender logos.', line: 'rows' },
    ],
  },
  {
    title: 'Calendar',
    sections: [
      { id: 'calendars', label: 'Calendars', description: 'Yours, your work feed and the ones you follow.', line: 'calcheck' },
      { id: 'sharing', label: 'Who sees what', description: 'How much each person sees of your events.', line: 'hidden' },
      { id: 'week', label: 'Week and holidays', description: 'First day, holidays, school terms, dinner.', line: 'calendarrange', only: 'adults' },
    ],
  },
  {
    title: 'Family',
    sections: [
      { id: 'people', label: 'People', description: 'Adults and kids in the household.', line: 'people' },
      { id: 'care-plan', label: 'Care plan', description: 'The usual week, places and family who help.', line: 'handoff', only: 'adults' },
    ],
  },
  {
    title: 'Connections and server',
    sections: [
      { id: 'connectors', label: 'Connected accounts', description: 'Microsoft, Google and iCloud.', line: 'plug' },
      { id: 'devices', label: 'Phones and apps', description: 'Sync with your phone and other apps.', line: 'smartphone' },
      { id: 'security', label: 'Sign-in and security', description: 'Password and where you are signed in.', line: 'shield' },
      { id: 'storage', label: 'Storage', description: 'Where everyone’s things live, and the mail cache.', line: 'database', only: 'admins' },
      { id: 'backups', label: 'Backups', description: 'Nightly backups and restore.', line: 'restore', only: 'admins' },
      { id: 'compass', label: 'Compass', description: 'The AI on your server, and what it does.', line: 'sparkle', only: 'admins' },
    ],
  },
];

/** Old page addresses, kept working: they open the page that now holds them. */
export const SETTINGS_MOVED: Readonly<Record<string, SettingsSection>> = {
  personal: 'calendars',
  'work-feed': 'calendars',
  'calendar-feeds': 'calendars',
  'family-space': 'week',
};

const ALL: readonly SettingsSectionDef[] = SETTINGS_GROUPS.flatMap((group) => group.sections);

/** Who is looking: what decides which pages they see. */
export interface SettingsViewer {
  role: string;
  admin: boolean;
}

/** Whether `viewer` sees the page; before the household is known (null) only the pages for everyone show. */
export function sectionVisible(section: SettingsSectionDef, viewer: SettingsViewer | null): boolean {
  if (!section.only) return true;
  if (!viewer || viewer.role !== 'adult') return false;
  return section.only === 'adults' || viewer.admin;
}

/** The groups as `viewer` sees them: hidden pages left out, and a group with none left out too. */
export function visibleGroups(viewer: SettingsViewer | null): ReadonlyArray<{ title: string; sections: readonly SettingsSectionDef[] }> {
  return kitVisibleGroups(SETTINGS_GROUPS, (section) => sectionVisible(section, viewer));
}

/** The page `/settings` opens at on a wide screen (a phone shows the list instead). */
export const FIRST_SECTION: SettingsSection = 'account';

export const SETTINGS_LABELS = Object.fromEntries(ALL.map((section) => [section.id, section.label])) as Record<SettingsSection, string>;

export function isSettingsSection(value: string): value is SettingsSection {
  return ALL.some((section) => section.id === value);
}

export function settingsSection(id: SettingsSection): SettingsSectionDef {
  return ALL.find((section) => section.id === id) ?? (ALL[0] as SettingsSectionDef);
}

export function settingsHref(id: SettingsSection): string {
  return `/settings/${id}`;
}
