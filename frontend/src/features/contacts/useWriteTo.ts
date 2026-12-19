/**
 * @file useWriteTo.ts
 * @description Writing to people from Contacts: an adult with a mail account in Harbour (their own or the Home mailbox) gets Harbour's compose with them in To (a home as one home chip), in the window on a desktop and on the compose page on a phone; anyone else (a kid, an adult with no account yet) gets a `mailto:` link to their addresses, for the device's own mail app. The accounts are read once, when the first mail is written from here.
 * Used by: the contacts list (row menu and the phone's swipe) and the open card (Write, a member's mail button, Message all).
 */
import { useCallback } from 'react';
import type { Recipient } from '@/api/composeTypes';
import { addressesOf } from '@/lib/compose';
import { mailtoHref } from '@/lib/contactLinks';
import { writesInHarbour } from '@/lib/contactRecipients';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { useMePerson } from '@/stores/mePerson';

export function useWriteTo(): (to: readonly Recipient[]) => Promise<void> {
  const { startNew } = useOpenDraft();
  const role = useMePerson()?.role;
  return useCallback(
    async (to: readonly Recipient[]) => {
      if (to.length === 0) return;
      let harbour = false;
      if (role === 'adult') {
        // The accounts store (and the mail API) loads with the first mail written from here, not with Contacts.
        const { useMailAccountsStore } = await import('@/stores/mailAccountsStore');
        if (!useMailAccountsStore.getState().loaded) await useMailAccountsStore.getState().reload();
        const now = useMailAccountsStore.getState();
        harbour = writesInHarbour(role, { forbidden: now.forbidden, accounts: now.accounts.length });
      }
      if (harbour) await startNew(undefined, to);
      else window.location.href = mailtoHref(addressesOf(to));
    },
    [role, startNew],
  );
}
