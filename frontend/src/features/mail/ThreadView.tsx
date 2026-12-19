/**
 * @file ThreadView.tsx
 * @description A conversation: an avatar rail with one folded card per older message (name, what it said, when, and a chevron that says it opens), "Show N more messages" for the middle ones, the newest message open in a card with its body (quoted text folded by the document), then Compass's quick replies when the newest mail asks something, then the foot (InlineCompose): the "Reply all to Koos and Mila" field, or the reply being written. A folded card opens when pressed (Enter or Space from the keyboard); an open one folds again from the chevron in its head, or a press on its head that is not on a name, a button or a selection, the newest one too. Both say their state (aria-expanded). On a phone the rail's avatars go, so the cards have the whole width. The rollup ("Found in this thread") is above, in the pane.
 * Used by: the thread pane, for a thread of more than one message.
 */
import { Fragment, useState, type MouseEvent, type ReactNode } from 'react';
import { ChromeIcon } from '@frameer/components';
import type { MessageRow, Participant, ThreadDetail } from '@/api/mailTypes';
import { dragSourceProps } from '@/lib/dnd/useDnd';
import { displayName, foldThread, messageWhen, moreMessagesLabel, replyAudience, rowTime, shortParticipant } from '@/lib/mailSelect';
import { useMailStore } from '@/stores/mailStore';
import { SenderAvatar } from '@/ui/SenderAvatar';
import { SenderCard } from '@/ui/SenderCard';
import { MessageBody } from './MessageBody';
import { useMessageColours } from './MessageColours';
import { ReplyFoot } from './InlineCompose';
import { QuickReplies } from './ThreadAi';
import { replyTarget } from '@/lib/compose';
import { useToday } from '@/lib/useToday';

function Avatar({ message, card = false }: { message: MessageRow; card?: boolean }) {
  const name = displayName(message.from);
  const avatar = <SenderAvatar person={message.from} initial={name.charAt(0).toUpperCase()} size={32} />;
  return card ? <SenderCard person={message.from} label={`${name}, contact card`}>{avatar}</SenderCard> : avatar;
}

/** A folded message: a card of one line that opens when pressed. */
function Line({ message, onOpen }: { message: MessageRow; onOpen: () => void }) {
  const today = useToday();
  return (
    <li className="flex items-center gap-3">
      <span className="contents max-sm:hidden">
        <Avatar message={message} />
      </span>
      <button
        type="button"
        onClick={onOpen}
        aria-expanded="false"
        className="group flex min-h-10 min-w-0 flex-1 items-center gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] py-2 pl-3.5 pr-2 text-left text-[13.5px] outline-none hover:border-[var(--line-2)] hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] active:bg-[var(--hover)] max-sm:min-h-11 max-sm:pl-3"
        data-testid="message-line"
      >
        <b aria-hidden="true" className="flex-shrink-0 font-semibold text-[var(--ink)]">{message.from.me ? 'You' : displayName(message.from)}</b>
        <span aria-hidden="true" className="min-w-0 flex-1 truncate text-[var(--ink-2)]">{message.snippet}</span>
        <span aria-hidden="true" data-time="" className="flex-shrink-0 text-[12px] tabular-nums text-[var(--ink-2)]">{rowTime(message.date, today)}</span>
        <ChromeIcon name="chevronDown" size={16} aria-hidden="true" className="flex-shrink-0 text-[var(--ink-2)] group-hover:text-[var(--ink)]" />
        <span className="sr-only">Open the message from {displayName(message.from)}, {rowTime(message.date, today)}</span>
      </button>
    </li>
  );
}

/** What in a message's head keeps its own press: a name (its contact card), a button, a link, a draggable address. */
const OWN_PRESS = 'button, a, input, [role="button"], [data-testid="header-address"]';

/** A press on the head folds the message, unless it was on something with its own press or ended a selection of text. */
function foldsOnPress(event: MouseEvent<HTMLElement>): boolean {
  const target = event.target;
  if (target instanceof Element && target.closest(OWN_PRESS)) return false;
  return (window.getSelection()?.toString() ?? '') === '';
}

/** A person in a message's header. Another person's address can be dragged into To, Cc or Bcc of the reply being written. */
function Address({ person, children }: { person: Participant; children: ReactNode }) {
  if (person.me || person.address === '') return <>{children}</>;
  return (
    <span data-testid="header-address" title={person.address} {...dragSourceProps({ kind: 'address', name: person.name, address: person.address })}>
      {children}
    </span>
  );
}

/** "you and Mila" with each other person draggable; the words are recipientsLine's. */
function Recipients({ people }: { people: readonly Participant[] }) {
  return (
    <>
      {people.map((p, i) => (
        <Fragment key={`${p.address}-${i}`}>
          {i === 0 ? '' : i === people.length - 1 ? ' and ' : ', '}
          <Address person={p}>{shortParticipant(p)}</Address>
        </Fragment>
      ))}
    </>
  );
}

function Card({ message, thread, account, subject, peek, onRead, onFold }: { message: MessageRow; thread: string; account: string; subject: string; peek: boolean; onRead?: () => void; onFold: () => void }) {
  const today = useToday();
  // Where a newsletter's Unsubscribe goes: on the sender's line, not alone above the body (MessageBody fills it).
  const [unsubscribeSlot, setUnsubscribeSlot] = useState<HTMLElement | null>(null);
  const colours = useMessageColours(message.from.address);
  return (
    <li className="flex items-start gap-3" data-testid="message-open">
      {/* On a phone the open mail takes the whole width: the sender's name opens the card, so the picture beside it goes. */}
      <span className="contents max-sm:hidden">
        <Avatar message={message} card />
      </span>
      <div className="min-w-0 flex-1 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-5 py-4 shadow-[var(--shadow-pill)] max-sm:px-3 max-sm:py-3 max-sm:[--frame-bleed:12px]">
        {/* The head folds the message when pressed (foldsOnPress); the chevron button is the same for the keyboard. */}
        <p className="-mx-2 -mt-1.5 mb-2 flex cursor-pointer flex-wrap items-center gap-x-2 rounded-[calc(var(--radius-list)-6px)] px-2 py-1 text-[13px] text-[var(--ink-2)] hover:bg-[var(--hover)]" data-testid="message-head" onClick={(event) => { if (foldsOnPress(event)) onFold(); }}>
          <b className="text-sm font-semibold text-[var(--ink)]">
            <Address person={message.from}>
              <SenderCard person={message.from}>{message.from.me ? 'You' : displayName(message.from)}</SenderCard>
            </Address>
          </b>
          <span>
            to <Recipients people={[...message.to, ...message.cc]} />
          </span>
          <span ref={setUnsubscribeSlot} className="contents" />
          <span data-time="" className="ml-auto tabular-nums">{messageWhen(message.date, today)}</span>
          {colours.button}
          <button
            type="button"
            aria-expanded="true"
            aria-label={`Fold the message from ${message.from.me ? 'you' : displayName(message.from)}`}
            title="Fold"
            onClick={onFold}
            data-testid="message-fold"
            className="-mr-1 flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-sm:h-10 max-sm:w-10"
          >
            <ChromeIcon name="chevronDown" size={16} aria-hidden="true" className="rotate-180" />
          </button>
        </p>
        <MessageBody message={message.id} messageId={message.messageId} thread={thread} account={account} subject={subject} sender={displayName(message.from)} peek={peek} onRead={onRead} original={colours.original} onDesigned={colours.onDesigned} unsubscribeSlot={unsubscribeSlot} />
      </div>
    </li>
  );
}

export function ThreadView({ detail }: { detail: ThreadDetail }) {
  const [more, setMore] = useState(false);
  const folded = foldThread(detail.messages);
  const newest = folded.open;
  // What the person opened and folded; anything else is as it comes: the newest open (also one that arrives while reading), the others folded.
  const [{ opened, shut }, setPicked] = useState<{ opened: readonly string[]; shut: readonly string[] }>({ opened: [], shut: [] });
  const isOpen = (m: MessageRow) => !shut.includes(m.id) && (opened.includes(m.id) || m.id === newest?.id);
  const open = (id: string) => setPicked((p) => ({ opened: [...p.opened.filter((x) => x !== id), id], shut: p.shut.filter((x) => x !== id) }));
  const fold = (id: string) => setPicked((p) => ({ opened: p.opened.filter((x) => x !== id), shut: [...p.shut.filter((x) => x !== id), id] }));
  const touched = useMailStore.getState().touched;
  const row = (m: MessageRow | null) =>
    m ? isOpen(m) ? <Card key={m.id} message={m} thread={detail.thread.id} account={detail.thread.account} subject={detail.thread.subject} peek onFold={() => fold(m.id)} /> : <Line key={m.id} message={m} onOpen={() => open(m.id)} /> : null;
  return (
    <div className="flex flex-col gap-4" data-testid="conversation">
      <ol aria-label="Messages" className="flex flex-col gap-3">
        {row(folded.first)}
        {folded.hidden.length > 0 ? (
          more ? (
            folded.hidden.map((m) => row(m))
          ) : (
            <li className="flex items-center gap-3">
              <span aria-hidden="true" className="flex h-8 w-8 flex-shrink-0 max-sm:hidden items-center justify-center rounded-full bg-[var(--paper-3)] text-xs font-semibold text-[var(--ink-2)]">
                {folded.hidden.length}
              </span>
              <button
                type="button"
                onClick={() => setMore(true)}
                className="h-9 flex-1 rounded-full max-sm:h-11 border border-dashed border-[var(--line-2)] px-3 text-left text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
              >
                {moreMessagesLabel(folded.hidden.length)}
              </button>
            </li>
          )
        ) : null}
        {row(folded.before)}
        {newest ? isOpen(newest) ? <Card key={newest.id} message={newest} thread={detail.thread.id} account={detail.thread.account} subject={detail.thread.subject} peek={false} onRead={touched} onFold={() => fold(newest.id)} /> : <Line key={newest.id} message={newest} onOpen={() => open(newest.id)} /> : null}
      </ol>
      {newest ? <QuickReplies detail={detail} message={newest} /> : null}
      {newest ? <ReplyFoot thread={detail.thread.id} {...replyAudience(replyTarget(detail.messages) ?? newest)} /> : null}
    </div>
  );
}
