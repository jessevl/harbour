/**
 * @file ComposeWindowBody.tsx
 * @description The compose window itself: the floating frame, the draft it opens in composeStore, and the rules for leaving it (close keeps the draft except a new mail nobody wrote in, which is discarded without a toast; close with changes that could not be saved asks first; expand opens the page, minimise folds it). A new mail while it is open brings it forward and puts the focus in it (To when it is empty, else the text). It is its own chunk, loaded when the first window opens, so the root layout carries only the `c` key and the mount point (ComposeWindow) and not the compose store and its API.
 * Used by: ComposeWindow (lazily).
 */
import { filesDropProps } from '@/lib/dropAttach';
import { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { isEmptyNewDraft } from '@/lib/emptyDraft';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { askLoseUnsaved } from '@/stores/unsavedDraft';
import { FloatingWindow } from '@/ui/FloatingWindow';
import { composeBodyChunk } from './composeChunks';

const ComposeBody = composeBodyChunk.Component;

export function ComposeWindowBody({ draftId }: { draftId: string }) {
  const navigate = useNavigate();
  const minimised = useComposeWindowStore((s) => s.minimised);
  const draft = useComposeStore((s) => s.draft);
  const status = useComposeStore((s) => s.status);
  const close = useCallback(() => useComposeWindowStore.getState().closeWindow(), []);
  const focusSeq = useComposeWindowStore((s) => s.focusSeq);
  const content = useRef<HTMLDivElement>(null);
  const seenFocus = useRef(focusSeq);

  // An inline reply takes composeStore's one open draft and minimises the window; the window opens its draft again when the reply ends.
  const yielded = useComposeWindowStore((s) => s.inline !== null);
  useEffect(() => {
    if (yielded) return;
    void useComposeStore.getState().open(draftId);
    return () => void useComposeStore.getState().close();
  }, [draftId, yielded]);
  useEffect(() => {
    if (status === 'missing' && !yielded) close();
  }, [status, yielded, close]);
  // What the draft opened with (the signature), to tell an empty mail from one that was written.
  const [openedWith, setOpenedWith] = useState<string | null>(null);
  const [title, setTitle] = useState('New message');
  // Adjusting state while rendering is React's way to follow a store without an effect.
  if (draft?.id === draftId) {
    if (openedWith === null) setOpenedWith(draft.body.text);
    const next = draft.subject || 'New message';
    if (next !== title) setTitle(next);
  }

  const ready = draft && draft.id === draftId ? draft : null;
  // A new mail while the window is open: the focus goes into it, where the person goes on writing.
  const hasTo = (ready?.to.length ?? 0) > 0;
  useEffect(() => {
    if (focusSeq === seenFocus.current || !ready) return;
    seenFocus.current = focusSeq;
    const el = content.current;
    const target = hasTo ? el?.querySelector<HTMLElement>('[contenteditable="true"]') : el?.querySelector<HTMLElement>('input[role="combobox"]');
    target?.focus();
  }, [focusSeq, ready, hasTo]);
  const discard = useCallback(() => {
    void useComposeStore.getState().discard().then((ok) => {
      if (ok) close();
    });
  }, [close]);
  // Close keeps the draft, unless it is a new mail nobody wrote anything in: that one is discarded at the server, without a toast.
  // What could not be saved is not dropped without a question.
  const leave = useCallback(async () => {
    const store = useComposeStore.getState();
    const d = store.draft;
    if (!d || d.id !== draftId) return close();
    if (isEmptyNewDraft(d, openedWith ?? '')) {
      if (await store.discard({ quiet: true })) close();
      return;
    }
    if (await store.saveNow()) return close();
    if (await askLoseUnsaved({ title: 'Close without saving?', consequence: 'closing the window loses it.', confirmLabel: 'Close and lose it' })) {
      await store.forgetUnsaved();
      close();
    }
  }, [draftId, openedWith, close]);
  const expand = useCallback(() => {
    close();
    void navigate({ to: '/mail/compose/$draftId', params: { draftId } });
  }, [close, navigate, draftId]);

  return (
    <FloatingWindow
      title={title}
      minimised={minimised}
      onMinimise={() => useComposeWindowStore.getState().setMinimised(!minimised)}
      onExpand={expand}
      onClose={() => void leave()}
    >
      <div ref={content} {...filesDropProps((files) => void useComposeStore.getState().attach(files))} className="flex min-h-0 flex-1 flex-col">
        {ready ? (
          <Suspense fallback={null}>
            <ComposeBody draft={ready} variant="window" onSent={close} onDiscard={discard} />
          </Suspense>
        ) : (
          <p role="status" className="px-4 pt-4 text-sm text-[var(--ink-2)]">
            Opening your draft…
          </p>
        )}
      </div>
    </FloatingWindow>
  );
}
