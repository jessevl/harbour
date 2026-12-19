/**
 * @file unsavedDraft.ts
 * @description The question asked before text that could not be saved is let go: "What you wrote last could not be saved yet, so … loses it." One promise-shaped helper over Frameer's confirm dialog, so every way of leaving a draft whose save failed (the window's Close, Escape on an inline reply, starting another draft) asks the same way. It resolves true when the person chooses to lose the text and false when they keep writing or dismiss the question.
 * Used by: composeStore (starting another draft), the compose window and the inline reply.
 */
import { useConfirmStore } from '@frameer/stores/confirmStore';

interface Copy {
  title: string;
  /** What leaving does to the text: "closing the window loses it". */
  consequence: string;
  confirmLabel: string;
}

export function askLoseUnsaved({ title, consequence, confirmLabel }: Copy): Promise<boolean> {
  return new Promise((resolve) => {
    let chosen = false;
    useConfirmStore.getState().requestConfirm({
      title,
      message: `What you wrote last could not be saved yet, so ${consequence}`,
      detail: 'Keep writing and it is tried again by itself.',
      confirmLabel,
      cancelLabel: 'Keep writing',
      variant: 'danger',
      onConfirm: () => {
        chosen = true;
        resolve(true);
      },
    });
    const stop = useConfirmStore.subscribe((state) => {
      if (state.isOpen) return;
      stop();
      if (!chosen) resolve(false);
    });
  });
}
