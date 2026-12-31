/**
 * @file ThreadPane.tsx
 * @description The open thread beside the list (and, on a phone, over it): the head (with Compass's gist under it for a long conversation, else its line about what is in the newest mail), the findings first (then a recipe Compass found, with Add to meals) ("Found in this mail" for one message, "Found in this thread" for a conversation: a tap to say yes), then the body or the conversation (drawn afresh for each thread, so "Show N more" and opened lines never carry over to the next one). It asks the store for the thread and shows what the store has (a thread kept in memory at once, else "Opening the thread…" after 200 ms); a thread the person cannot read says so, as the server's 404 does.
 * Used by: the mail page.
 */
import { useEffect, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { STAGE_SCROLL, stageScroll } from '@frameer/shell/parts';
import type { MessageRow, ThreadDetail } from '@/api/mailTypes';
import { displayName, replyAudience, subjectOf } from '@/lib/mailSelect';
import { useMailOffline } from '@/stores/mailOffline';
import { useMailStore } from '@/stores/mailStore';
import { FoundCard } from './FoundCard';
import { attachWhenOpen, filesDropProps } from '@/lib/dropAttach';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { Late } from './Late';
import { useStartDraft } from './replyStart';
import { MessageBody } from './MessageBody';
import { useMessageColours } from './MessageColours';
import { ReplyFoot } from './InlineCompose';
import { ThreadHeader } from './ThreadHeader';
import { ThreadView } from './ThreadView';
import { QuickReplies, ThreadGist, ThreadLine } from './ThreadAi';
import { RecipeCard } from './RecipeCard';

/** One mail: its head (with "Show original colours" for designed mail in the dark theme), what was found in it, its body and the reply field. */
function SingleMail({ detail, only, phone }: { detail: ThreadDetail; only: MessageRow; phone: boolean }) {
  const colours = useMessageColours(only.from.address);
  // Where a newsletter's Unsubscribe goes on a phone: at the end of the sender's line (MessageBody fills it).
  const [unsubscribeSlot, setUnsubscribeSlot] = useState<HTMLElement | null>(null);
  return (
    <>
      <ThreadHeader detail={detail} extra={colours.button} slotRef={setUnsubscribeSlot} />
      <ThreadLine detail={detail} />
      {phone ? null : <FoundCard findings={detail.findings} scope="mail" />}
      {detail.ai?.recipe ? <RecipeCard recipe={detail.ai.recipe} /> : null}
      <MessageBody message={only.id} messageId={only.messageId} thread={detail.thread.id} account={detail.thread.account} subject={detail.thread.subject} sender={displayName(only.from)} onRead={useMailStore.getState().touched} unsubscribeSlot={phone ? unsubscribeSlot : null} original={colours.original} onDesigned={colours.onDesigned} />
      {only.from.me ? null : (
        <>
          <QuickReplies detail={detail} message={only} />
          <ReplyFoot thread={detail.thread.id} {...replyAudience(only)} />
        </>
      )}
    </>
  );
}

export function ThreadPane({ thread }: { thread: string }) {
  // Only these three: the rows, the busy flags and the rest of the store change while a thread opens, and none of them is drawn here.
  const { detail, detailId, detailFailed } = useMailStore(useShallow((s) => ({ detail: s.detail, detailId: s.detailId, detailFailed: s.detailFailed })));
  const phone = useIsMobile();
  const notHere = useMailOffline((s) => s.missing === thread);
  const start = useStartDraft();
  // A file dropped on the thread goes to the reply being written there, or starts one.
  const dropProps = filesDropProps((files) => {
    const open = useComposeWindowStore.getState().inline?.thread === thread;
    if (open) return attachWhenOpen(files);
    void start('reply').then((started) => started && attachWhenOpen(files));
  });
  useEffect(() => {
    void useMailStore.getState().open(thread);
    return () => void useMailStore.getState().open(null);
  }, [thread]);

  if (detailFailed && notHere) {
    return (
      <p role="status" className="px-8 py-10 text-sm text-[var(--ink-2)]" data-testid="thread-not-on-device">
        Not on this device yet. Open it once while you are online and it will be here next time.
      </p>
    );
  }
  if (detailFailed) {
    return (
      <p role="status" className="px-8 py-10 text-sm text-[var(--ink-2)]" data-testid="thread-missing">
        This mail is not there, or it is not yours to read.
      </p>
    );
  }
  if (!detail || detailId !== thread) {
    return (
      <Late>
        <p role="status" className="px-8 py-10 text-sm text-[var(--ink-2)]">
          Opening the thread…
        </p>
      </Late>
    );
  }
  const conversation = detail.messages.length > 1;
  const only = detail.messages[0];
  return (
    <article aria-label={subjectOf(detail.thread.subject)} data-open-thread={thread} {...stageScroll} {...dropProps} className={`h-full overflow-y-auto ${STAGE_SCROLL} max-md:pt-[var(--phone-top)] max-md:pb-[var(--phone-bottom)]`} data-own-scroll data-testid="thread-pane">
      <div className="mx-auto flex w-full max-w-[760px] flex-col gap-[18px] px-10 pb-24 pt-7 max-sm:px-3 max-sm:pt-3 max-sm:[--frame-bleed:12px]">
        {conversation || !only ? (
          <>
            <ThreadHeader detail={detail} />
            <ThreadGist detail={detail} />
            <ThreadLine detail={detail} />
            {phone ? null : <FoundCard findings={detail.findings} scope={conversation ? 'thread' : 'mail'} />}
            {detail.ai?.recipe ? <RecipeCard recipe={detail.ai.recipe} /> : null}
            {conversation ? <ThreadView key={detail.thread.id} detail={detail} /> : null}
          </>
        ) : (
          <SingleMail detail={detail} only={only} phone={phone} />
        )}
      </div>
    </article>
  );
}
