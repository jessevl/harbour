/**
 * @file ThreadAi.tsx
 * @description What Compass wrote about the open thread, each piece on the AI mark and only when the server has it (made in the background; nothing waits for it and nothing shows while it is missing): the gist, two or three short sentences above a conversation of four mails or more (who asks what, what was decided, what is still open for you; "Gist by AI", never clamped), for a thread without a gist the line its row has in the list, what is in the newest mail ("In it"), and quick replies, two or three chips above the reply field for a mail that asks something. A chip starts the reply with its words first in the composer; it never sends. The chips go once a reply is started.
 * Used by: the thread pane (gist, line) and the conversation and the reader (quick replies).
 */
import { AiChip, AiInline } from '@frameer/components/ui/ai';
import type { MessageRow, ThreadDetail } from '@/api/mailTypes';
import { replyDraftOf } from '@/lib/draftWords';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { useStartDraft } from './replyStart';

/** The gist above a conversation of four mails or more: a short paragraph, shown whole. */
export function ThreadGist({ detail }: { detail: ThreadDetail }) {
  const gist = detail.ai?.gist;
  if (!gist || detail.messages.length < 4) return null;
  return (
    <AiInline label="Gist by AI" model={gist.model} source="this thread" className="px-2.5 py-1.5 text-[13.5px] leading-[1.5]" testId="thread-gist">
      {gist.text}
    </AiInline>
  );
}

/** What is in the newest mail, in one line, where there is no gist to say it. */
export function ThreadLine({ detail }: { detail: ThreadDetail }) {
  const line = detail.thread.aiLine;
  if (!line || (detail.ai?.gist && detail.messages.length >= 4)) return null;
  return (
    <AiInline label="In it" model={line.model} source="the newest mail" className="px-2.5 py-1.5 text-[13.5px] leading-[1.5]" testId="thread-line">
      {line.text}
    </AiInline>
  );
}

/** Two or three replies to `message` (the newest mail, from someone else), while no reply to the thread is started. */
export function QuickReplies({ detail, message }: { detail: ThreadDetail; message: MessageRow }) {
  const start = useStartDraft();
  const inline = useComposeWindowStore((s) => s.inline);
  const drafts = useComposeStore((s) => s.drafts);
  const replies = detail.ai?.replies;
  if (!replies || replies.message !== message.id || message.from.me) return null;
  if (inline?.thread === detail.thread.id || replyDraftOf(drafts, detail.thread.id)) return null;
  return (
    <div role="group" aria-label="Quick replies, suggested by AI" className="flex flex-wrap gap-2" data-testid="quick-replies">
      {replies.replies.map((reply) => (
        <AiChip key={reply} title="Put this reply in the composer" onClick={() => void start('reply', message, reply)}>
          {reply}
        </AiChip>
      ))}
    </div>
  );
}
