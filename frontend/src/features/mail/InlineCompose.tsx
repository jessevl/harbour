/**
 * @file InlineCompose.tsx
 * @description Where Reply meets compose on a desktop: at the foot of the open thread, the "Reply to Koos" field (with "Reply all" beside it when others are on the mail), which starts a draft (or, when a reply is already in progress for the thread, a "Draft" row with what was written and Continue, which reopens it), and, once one is started, the reply itself as a card (ComposeBody, compact: one To line, the rest behind "Details"). Escape (when nothing inside, a menu, a link field or the suggestions, took it first) keeps the draft and folds the card back to the field; the card scrolls into view when it opens (the draft is in Drafts); Discard deletes it; Send leaves the person on the thread, and Undo comes back here. A phone and a thread that is not open take the compose page instead (replyStart).
 * Used by: the conversation and the reader.
 */
import { useCallback, useEffect, useRef } from 'react';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { askLoseUnsaved } from '@/stores/unsavedDraft';
import { ComposeBody } from './ComposeBody';
import { draftPreview, replyDraftOf } from '@/lib/draftWords';
import { useStartDraft } from './replyStart';

function Card({ draftId }: { draftId: string }) {
  const draft = useComposeStore((s) => s.draft);
  const status = useComposeStore((s) => s.status);
  const card = useRef<HTMLDivElement>(null);
  const fold = useCallback(() => useComposeWindowStore.getState().closeInline(), []);

  useEffect(() => {
    void useComposeStore.getState().open(draftId);
    return () => void useComposeStore.getState().close();
  }, [draftId]);
  // The card is only there once the draft has loaded; then the pane scrolls (smoothly) so the toolbar and the first lines are in view, not below the fold.
  const ready = draft?.id === draftId;
  useEffect(() => {
    if (ready) card.current?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' });
  }, [ready]);
  // Another draft taking the store (the window, the page) ends this card; its draft was saved first.
  const had = useRef(false);
  useEffect(() => {
    if (draft?.id === draftId) had.current = true;
    else if ((draft && had.current) || status === 'missing') fold();
  }, [draft, draftId, status, fold]);
  // Escape keeps the draft and folds the card, unless its last text could not be saved: that is not dropped without a question.
  const leave = useCallback(async () => {
    if (await useComposeStore.getState().saveNow()) return fold();
    if (await askLoseUnsaved({ title: 'Fold the reply without saving?', consequence: 'folding the reply loses it.', confirmLabel: 'Fold and lose it' })) {
      await useComposeStore.getState().forgetUnsaved();
      fold();
    }
  }, [fold]);
  const discard = useCallback(() => {
    void useComposeStore.getState().discard().then((ok) => {
      if (ok) fold();
    });
  }, [fold]);

  if (!draft || draft.id !== draftId) {
    return (
      <p role="status" className="px-1 text-sm text-[var(--ink-2)]">
        Opening your reply…
      </p>
    );
  }
  return (
    <div ref={card} data-testid="inline-compose" className="scroll-mb-6">
      <ComposeBody draft={draft} variant="inline" onSent={fold} onDiscard={discard} onEscape={() => void leave()} />
    </div>
  );
}

/** The foot of a thread: the reply field, or the reply being written. `reply` is who Reply answers ("Koos": the sender only); `all` who Reply all adds ("Koos and Mila"), empty when there is no one more. */
export function ReplyFoot({ thread, reply, all }: { thread: string; reply: string; all: string }) {
  const start = useStartDraft();
  const inline = useComposeWindowStore((s) => s.inline);
  const drafts = useComposeStore((s) => s.drafts);
  if (inline && inline.thread === thread) return <Card draftId={inline.draft} />;
  // A reply already started for this thread: the foot says so and picks it up (one reply draft per thread).
  const started = replyDraftOf(drafts, thread);
  if (started) {
    const written = draftPreview(started.body.text, 80);
    const toAll = started.kind === 'reply-all';
    return (
      <button type="button" data-testid="reply-draft" aria-label={`${toAll ? 'Reply all to' : 'Reply to'} ${toAll ? all : reply}: continue your draft`} onClick={() => void start(started.kind === 'reply-all' ? 'reply-all' : 'reply')} className="flex min-h-11 w-full items-center gap-2.5 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-3.5 text-left text-sm text-[var(--ink-2)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <span className="shrink-0 rounded-full bg-[var(--coral-soft)] px-2 text-[11.5px] text-[var(--coral-ink)]">Draft</span>
        <span className="min-w-0 flex-1 truncate">{written || `Your reply to ${toAll ? all : reply}`}</span>
        <span className="shrink-0 text-[13px] font-medium text-[var(--ink)]">Continue</span>
      </button>
    );
  }
  const cls = 'flex h-11 items-center rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-3.5 text-left text-sm text-[var(--ink-2)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
  return (
    <div className="flex gap-2">
      <button type="button" onClick={() => void start('reply')} className={`${cls} min-w-0 flex-1`}>
        <span className="truncate">Reply to {reply}</span>
      </button>
      {all ? (
        <button type="button" aria-label={`Reply all to ${all}`} title={`Reply all to ${all}`} onClick={() => void start('reply-all')} className={`${cls} shrink-0 font-medium text-[var(--ink)]`}>
          Reply all
        </button>
      ) : null}
    </div>
  );
}
