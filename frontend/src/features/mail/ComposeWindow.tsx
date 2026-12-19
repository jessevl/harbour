/**
 * @file ComposeWindow.tsx
 * @description The one window a new mail opens in, over whatever screen is open and across the app: it is mounted in the root layout, so it stays while the person moves from Mail to the Calendar and back. Minimise folds it to its title bar (what is written stays), Expand opens the draft on the compose page, Close keeps the draft (it is in Drafts), except a new mail with no recipient, subject or text, which is discarded at the server. A reply written inline minimises the window and the window comes back when the reply ends. The title is "New message", or the subject once there is one. The `c` key opens it from anywhere in the app. At start it also opens a draft whose text the server never got (draftRecovery). A phone never gets the window (it opens the compose page as a sheet), and opening the compose page ends the window, since the page takes the open draft.
 * Used by: the root layout.
 */
import { Suspense, useEffect } from 'react';
import { useRouterState } from '@tanstack/react-router';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { useShortcut } from '@/lib/shortcuts';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { composeWindowChunk } from './composeChunks';

const Window = composeWindowChunk.Component;
let recovered = false;

export function ComposeWindow() {
  const { startNew, open } = useOpenDraft();
  // Text a closed page left on the device comes back once, at start (stores/draftRecovery).
  useEffect(() => {
    if (recovered) return;
    recovered = true;
    void import('@/stores/draftRecovery').then((m) => m.recoverDrafts(open));
  }, [open]);
  useShortcut('compose.new', () => void startNew());
  const draftId = useComposeWindowStore((s) => s.draft);
  const isMobile = useIsMobile();
  const onPage = useRouterState({ select: (s) => s.location.pathname.startsWith('/mail/compose/') });
  useEffect(() => {
    if (draftId && (isMobile || onPage)) useComposeWindowStore.getState().closeWindow();
  }, [draftId, isMobile, onPage]);
  return draftId && !isMobile && !onPage ? (
    <Suspense fallback={null}>
      <Window key={draftId} draftId={draftId} />
    </Suspense>
  ) : null;
}
