/**
 * @file ThreadHeader.tsx
 * @description The head of an open thread: the subject at 26 px ("(No subject)" when there is none; a long one wraps, even a single long word), who it is from and to with the time and, for a conversation, how many messages since when. Which mailbox it is in (with more than one account) shows as a tag; a starred one shows its star. Under it, a line for each event made from its mails (ThreadEvents). No tags per child.
 * Used by: the thread pane.
 */
import type { ReactNode } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { ThreadDetail } from '@/api/mailTypes';
import { accountTag } from '@/lib/mailAccounts';
import { displayName, messageWhen, recipientsLine, subjectOf } from '@/lib/mailSelect';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { SenderAvatar } from '@/ui/SenderAvatar';
import { SenderCard } from '@/ui/SenderCard';
import { Tag } from '@/ui/Tag';
import { ThreadEvents } from './ThreadEvents';
import { useToday } from '@/lib/useToday';
import { dayLabel } from '@/lib/calendarDates';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { foldParts } from '@/lib/mailFindings';
import { PhoneFold } from './PhoneFold';

export function ThreadHeader({ detail, extra = null, slotRef }: { detail: ThreadDetail; extra?: ReactNode; slotRef?: (el: HTMLElement | null) => void }) {
  const today = useToday();
  const { thread, messages } = detail;
  const tag = useMailAccountsStore((s) => accountTag(s.accounts, thread.account)?.full ?? '');
  const newest = messages[messages.length - 1];
  const first = messages[0];
  const from = newest?.from;
  const phone = useIsMobile();
  // The mailbox joins the sender's line when nothing else is folded under it (no found things, no event).
  const folded = foldParts(detail, messages.length > 1 ? 'thread' : 'mail').length > 0;
  if (phone) {
    // One line, "From · time", and the extras folded into one row: the text starts in the first third of the screen.
    return (
      <header className="flex flex-col gap-2" data-testid="thread-head">
        <h1 className="sr-only" data-testid="thread-subject">
          {subjectOf(thread.subject)}
        </h1>
        <div className="flex min-h-7 items-center gap-2 text-[13.5px] text-[var(--ink-2)]">
          {from ? (
            <SenderCard person={from} label={`${displayName(from)}, contact card`}>
              <SenderAvatar person={from} size={22} />
            </SenderCard>
          ) : null}
          <span className="@container min-w-0 flex-1">
            <span className="flex items-baseline whitespace-nowrap">
              <b className="min-w-0 truncate font-semibold text-[var(--ink)]">{messages.length > 1 ? thread.who : from ? displayName(from) : ''}</b>
              {messages.length > 1 ? <span className="flex-shrink-0">{` · ${messages.length} messages${first ? ` since ${dayLabel(first.date.slice(0, 10)).replace(/^\w+ /, '')}` : ''}`}</span> : newest ? <span className="flex-shrink-0"> · <span data-time="">{messageWhen(newest.date, today)}</span></span> : null}
              {tag && !folded ? <span className="hidden flex-shrink-0 @[300px]:inline">{` · in ${tag}`}</span> : null}
            </span>
          </span>
          <span ref={slotRef} className="flex-shrink-0" />
          {extra}
        </div>
        <PhoneFold detail={detail} scope={messages.length > 1 ? 'thread' : 'mail'} tag={tag} />
      </header>
    );
  }
  return (
    <header className="flex flex-col gap-2.5">
      <h1 className="flex items-start gap-2 text-[26px] font-bold leading-tight tracking-[-0.02em] text-[var(--ink)] max-md:sr-only" data-testid="thread-subject">
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{subjectOf(thread.subject)}</span>
        {thread.flagged ? (
          <span className="mt-1.5 text-[var(--ink)]" title="Starred" data-testid="thread-starred">
            <LineIcon name="star" size={20} inherit />
          </span>
        ) : null}
      </h1>
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5 text-[13.5px] text-[var(--ink-2)]">
        {from ? (
          <SenderCard person={from} label={`${displayName(from)}, contact card`}>
            <SenderAvatar person={from} size={24} />
          </SenderCard>
        ) : null}
        {messages.length > 1 ? (
          <span>
            <b className="font-semibold text-[var(--ink)]">{thread.who}</b> · {messages.length} messages{first ? ` since ${dayLabel(first.date.slice(0, 10)).replace(/^\w+ /, '')}` : ''}
          </span>
        ) : from && newest ? (
          <span>
            <b className="font-semibold text-[var(--ink)]"><SenderCard person={from}>{displayName(from)}</SenderCard></b> to {recipientsLine([...newest.to, ...newest.cc])} · <span data-time="">{messageWhen(newest.date, today)}</span>
          </span>
        ) : null}
        {extra || tag ? (
          <span className="ml-auto flex items-center gap-1.5">
            {extra}
            {tag ? <Tag label={`In ${tag}`} /> : null}
          </span>
        ) : null}
      </div>
      <ThreadEvents events={detail.events} />
    </header>
  );
}
