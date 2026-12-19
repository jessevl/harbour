/**
 * @file useOpenDraft.ts
 * @description Where a draft opens: a new mail goes into the compose window over the current screen; on a phone, and when the compose page is already open, it opens on the page (`/mail/compose/<draft>`), as a full-screen sheet on the phone. `startNew` makes the draft on the server first, from the account given, else the account whose folder is on screen (else the server's choice, the person's first account); while the window is open it brings that window forward instead and makes nothing (product.md: one window). Given people (`to`, a mail written from Contacts), the new draft starts with them in To, or they are added to To of the window that comes forward.
 * Used by: Contacts (Write, Message all), the mail page, the pane's New mail button, the account menu, the palette, the `c` key, the Drafts page and the Undo toast.
 */
import { useCallback } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useIsMobile } from '@frameer/shell/useShellMode';
import type { Recipient } from '@/api/composeTypes';
import { holdKeys, releaseKeys } from '@/lib/keyHold';
import { useComposeWindowStore } from '@/stores/composeWindowStore';

const onComposePage = () => window.location.pathname.startsWith('/mail/compose/');

export function useOpenDraft(): { open: (draft: string) => void; startNew: (account?: string, to?: readonly Recipient[]) => Promise<void> } {
  const navigate = useNavigate();
  const isMobile = useIsMobile();
  const open = useCallback(
    (draft: string) => {
      if (isMobile || onComposePage()) void navigate({ to: '/mail/compose/$draftId', params: { draftId: draft } });
      else useComposeWindowStore.getState().openWindow(draft);
    },
    [isMobile, navigate],
  );
  const startNew = useCallback(
    async (account?: string, to: readonly Recipient[] = []) => {
      holdKeys();
      const windowed = !isMobile && !onComposePage();
      if (windowed && useComposeWindowStore.getState().focusWindow()) {
        // One window: the people asked for join the mail being written, which comes forward with them in To.
        const draft = useComposeWindowStore.getState().draft;
        if (draft && to.length > 0) {
          const { useComposeStore } = await import('@/stores/composeStore');
          await useComposeStore.getState().addRecipients(draft, to);
        }
        releaseKeys();
        return;
      }
      // The compose store and the accounts (and their API) load on the first new mail, not with the shell.
      const [{ useComposeStore }, { useMailAccountsStore }, { accountOnScreen }] = await Promise.all([import('@/stores/composeStore'), import('@/stores/mailAccountsStore'), import('@/lib/compose')]);
      const from = account || accountOnScreen(window.location.pathname, useMailAccountsStore.getState().folders);
      const id = await useComposeStore.getState().start(from ? { kind: 'new', account: from } : { kind: 'new' }, to);
      if (id) open(id);
      else releaseKeys();
    },
    [isMobile, open],
  );
  return { open, startNew };
}
