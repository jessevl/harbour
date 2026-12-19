/**
 * @file UndoToast.tsx
 * @description The toast after Send, Send later and Discard: "Sent to Wil and Silke", "Scheduled for Monday 07:30" or "Draft discarded", with Undo and the seconds left. It is Frameer's pill toast (`toastWithAction`), mounted in the root layout so it shows over every section (a mail sent from the compose window over the Calendar too); the toast pauses while the pointer or the focus is on it. It reads the small undoToastStore, not the compose store, so the shell does not load compose; Undo loads it. Each toast is shown once, for the time its Undo has left, so a screen that mounts later never shows an old toast with a fresh countdown. Undo of a send opens the draft on the compose page; Undo of a discard opens the draft again where a new draft would open.
 * Used by: the root layout.
 */
import { useEffect } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { toastWithAction, useToastStore } from '@frameer/components';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { useUndoToastStore } from '@/stores/undoToastStore';

/** Below this much time left a toast is not worth showing (its Undo would end as it appears). */
const MIN_LEFT_MS = 1000;

/** The toast on screen and the store toast it shows, kept outside the component so a second mount never shows the same toast again. */
let shown: { id: number; toast: string } | null = null;

export function UndoToast() {
  const toast = useUndoToastStore((s) => s.toast);
  const navigate = useNavigate();
  const { open } = useOpenDraft();

  useEffect(() => {
    if (!toast) {
      // Undo pressed elsewhere, or the time ran out: the pill goes too.
      if (shown) useToastStore.getState().removeToast(shown.toast);
      shown = null;
      return;
    }
    if (shown?.id === toast.id) return;
    // A newer toast replaces the one before, as the store's single Undo does.
    if (shown) useToastStore.getState().removeToast(shown.toast);
    shown = null;
    const left = toast.until - Date.now();
    if (left < MIN_LEFT_MS) return;
    const undo = async () => {
      const { useComposeStore } = await import('@/stores/composeStore');
      if (toast.kind === 'discarded') {
        const draft = useComposeStore.getState().undoDiscard();
        if (draft) open(draft);
        return;
      }
      const draft = await useComposeStore.getState().undo();
      if (draft) void navigate({ to: '/mail/compose/$draftId', params: { draftId: draft } });
    };
    shown = { id: toast.id, toast: toastWithAction(toast.text, { label: 'Undo', onClick: () => void undo() }, { duration: left, variant: 'tinted' }) };
  }, [toast, navigate, open]);

  return null;
}
