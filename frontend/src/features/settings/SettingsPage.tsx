/**
 * @file SettingsPage.tsx
 * @description One page of Settings on the stage (`/settings/<section>`): a centred column that opens with the page's neutral icon tile left of a 22 px title and its one line (below 768 px the large title is the only title, so the page heading gives way), then the page, built from Frameer's settings kit (`SettingsPageFrame`, `@frameer/settings`). The care plan gets the stage's width, every other page a reading column. Settings › Care plan is the care feature's page, which the Settings route hands in as `children`. The pages are listed in the Settings pane; the docked bar's breadcrumb reads Settings > the page.
 *
 * Used by: the `/settings/$section` route, as a lazy chunk.
 */
import type { ReactNode } from 'react';
import { SettingsPageFrame } from '@frameer/settings';
import { ProfileSettings } from './ProfileSettings';
import { KeyboardSettings } from './KeyboardSettings';
import { ConnectorsSettings } from './ConnectorsSettings';
import { AppearanceSettings } from './AppearanceSettings';
import { PeopleSettings } from './PeopleSettings';
import { DevicesSettings } from './DevicesSettings';
import { WeekSettings } from './WeekSettings';
import { MailAccountsSettings } from './MailAccountsSettings';
import { MailListSettings } from './MailListSettings';
import { NotificationsSettings } from './NotificationsSettings';
import { CalendarsSettings } from './CalendarsSettings';
import { SharingSettings } from './SharingSettings';
import { StorageSettings } from './StorageSettings';
import { BackupsSettings } from './BackupsSettings';
import { CompassSettings } from './CompassSettings';
import { SignInSettings } from './SignInSettings';
import { settingsSection, type SettingsSection } from '@/lib/settingsSections';

function Page({ id }: { id: SettingsSection }) {
  switch (id) {
    case 'account':
      return <ProfileSettings />;
    case 'appearance':
      return <AppearanceSettings />;
    case 'notifications':
      return <NotificationsSettings />;
    case 'shortcuts':
      return <KeyboardSettings />;
    case 'mail-accounts':
      return <MailAccountsSettings />;
    case 'mail-list':
      return <MailListSettings />;
    case 'calendars':
      return <CalendarsSettings />;
    case 'sharing':
      return <SharingSettings />;
    case 'week':
      return <WeekSettings />;
    case 'people':
      return <PeopleSettings />;
    case 'care-plan':
      // The care plan is the care feature's page; the Settings route hands it in (`children`), since one feature never imports another.
      return null;
    case 'connectors':
      return <ConnectorsSettings />;
    case 'devices':
      return <DevicesSettings />;
    case 'security':
      return <SignInSettings />;
    case 'storage':
      return <StorageSettings />;
    case 'backups':
      return <BackupsSettings />;
    case 'compass':
      return <CompassSettings />;
  }
}

/** The care plan is a wide picture of the week: it gets the stage's width, the other pages a reading column. */
const WIDE: ReadonlySet<SettingsSection> = new Set(['care-plan']);

export function SettingsPage({ section, children }: { section: SettingsSection; children?: ReactNode }) {
  const { label, description, line } = settingsSection(section);
  return (
    <SettingsPageFrame title={label} description={description} line={line} wide={WIDE.has(section)}>
      {/* Remounting per page starts each one with fresh state. */}
      {children ?? <Page key={section} id={section} />}
    </SettingsPageFrame>
  );
}
