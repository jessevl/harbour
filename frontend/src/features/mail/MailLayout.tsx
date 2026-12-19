/**
 * @file MailLayout.tsx
 * @description The parent of the mail routes: it loads the person's accounts and follows their realtime topics (`mail/<account>`), so the pane, the list, the open thread, Drafts and Scheduled share one connection. (Compose's Undo toast is the root layout's, so it shows over every section.) It does not wait for the accounts (the combined boxes need none): the mail shows while they load, and once they are known it says so plainly when there are no accounts yet (a link to Settings › Mail accounts) or when mail is not for this person (kids and helpers have none). The router splits it into its own chunk, so mail stays out of the entry bundle.
 * Used by: the `/mail` route.
 */
import { useEffect } from 'react';
import { Outlet } from '@tanstack/react-router';
import { AppLink } from '@frameer/shell/AppLink';
import { SectionEmpty } from '@/ui/SectionEmpty';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useComposeStore } from '@/stores/composeStore';
import { useMailStore } from '@/stores/mailStore';

export function MailLayout() {
  const { accounts, loaded, forbidden } = useMailAccountsStore();
  // Keyed by ids so a state change (indexing, syncing) does not restart the topics.
  const key = accounts.map((a) => a.id).join(',');

  useEffect(() => useMailAccountsStore.getState().start(), []);
  useEffect(() => useMailStore.getState().start(key === '' ? [] : key.split(',')), [key]);
  useEffect(() => (key === '' ? undefined : useComposeStore.getState().follow(key.split(','))), [key]);

  if (loaded && forbidden) {
    return (
      <SectionEmpty section="mail" title="Mail is not for you" testId="mail-forbidden">
        Mail is for the adults of the household.
      </SectionEmpty>
    );
  }
  if (loaded && accounts.length === 0) {
    return (
      <SectionEmpty
        section="mail"
        title="No mail account yet"
        testId="mail-no-accounts"
        action={
          <AppLink href="/settings/mail-accounts" className="inline-flex h-10 items-center rounded-full bg-[var(--coral-strong)] px-4 text-sm font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            Add a mail account
          </AppLink>
        }
      >
        Harbour reads and sends mail through your own provider. Add your address and it finds the settings.
      </SectionEmpty>
    );
  }
  return <Outlet />;
}
