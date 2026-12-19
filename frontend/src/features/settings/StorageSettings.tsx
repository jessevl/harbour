/**
 * @file StorageSettings.tsx
 * @description Settings › Storage, for the household's admins: where each person's calendar, contacts and mail live, with their connections (StorageRows), and the server's mail cache with Empty (MailCacheCard). The page is hidden from anyone else, and the Settings route says who it is for when its address is opened.
 * Used by: the settings page.
 */
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { MailCacheCard } from './MailCacheCard';
import { StorageRows } from './StorageRows';

export function StorageSettings() {
  const household = useHouseholdStore((s) => s.household);
  const admin = useMePerson()?.admin === true;
  return (
    <div className="space-y-6" data-testid="storage-settings">
      {household ? <StorageRows people={household.people} admin={admin} /> : null}
      <MailCacheCard />
    </div>
  );
}
