/**
 * @file ThreadRow.tsx
 * @description A thread's row in a list, on one grid down the whole list: the sender's avatar or a stack of the people in a conversation, which is also the row's checkbox (a ring of the same size takes the avatar's place while the pointer is on it or the keyboard on the checkbox, always once something is selected, on a phone only in Select mode), so no room is kept beside it and the rows share their left edge with the Updates row and the headings; the words (who, how many messages, "No reply yet", the account tag, then the subject ("(No subject)" when it has none) and the start of the text, or what is in the mail in one line, written by Compass on the AI mark, when it has one), and the end column (the coral unread dot and the time, "Until Mon 07:30" for a snoozed thread, with the paperclip and a kept star under it in fixed places). Comfortable density (the default) is three lines (who, the subject, then the start of the text on a line of its own) with room around them; Compact (a device choice, mailPrefsStore) is one line without the avatar: its unread dot leads the row and the checkbox takes the dot's place. Updates stay quiet: no bold, no dot.
 * The row is a rounded fill inside its group's card (current: coral-soft with the coral-line ring; selected: coral-soft; hover: the hover ink), inset by the card's padding, so nothing of it is clipped by the card's corners; the hairline between rows starts where the words do and steps aside for a lit row.
 * On a desktop, while the pointer or the keyboard focus is on the row, its quick actions (RowTray: the person's choice, then the … menu) take the end column's place, so they never sit over text; the row's tooltip is the full date. The open thread's row shows them too, like any other. On a phone the two swipes are the person's choice too (SwipeRow; the menu is the visible way). A right click, a long press, the Menu key or Shift+F10 open its menu (threadMenu); while it is open the row carries the coral-line ring. Shift-click on the checkbox or the row extends from the last one, Ctrl/Cmd-click toggles; on a phone in Select mode a tap selects instead of opening. A row hovered or focused for 120 ms fetches its thread ahead, so it opens at once. The checkbox says its state itself; the row stays a list item, since aria-selected is not allowed on one and a listbox or grid would take the mail keys.
 * Used by: the thread list (a box, a folder and the phone's Mail tab).
 */
import { AiInline } from '@frameer/components/ui/ai';
import { memo, useEffect, useRef, useState, type FocusEvent, type MouseEvent, type RefObject } from 'react';
import { AppLink } from '@frameer/shell/AppLink';
import { ChromeIcon } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Hue } from '@/api';
import type { Participant, ThreadRow as Row } from '@/api/mailTypes';
import { compactTag, rowAccountTag } from '@/lib/mailAccounts';
import { displayName, messageWhen, rowTime, subjectOf } from '@/lib/mailSelect';
import type { Place } from '@/lib/mailSelection';
import { useShallow } from 'zustand/react/shallow';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { snoozeUntilLabel } from '@/lib/snooze';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { useMailStore } from '@/stores/mailStore';
import { RowTray } from './RowTray';
import { COUNT_BADGE as COUNT } from './rowBadges';
import { useRowSwipes } from './rowQuickActions';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { SenderAvatar } from '@/ui/SenderAvatar';
import { SwipeRow } from '@/ui/SwipeRow';
import { enterRow, leaveRow, useRowHovered } from '@/lib/rowHover';
import { dragSourceProps } from '@/lib/dnd/useDnd';
import { useThreadMenu } from './useThreadMenu';

function Avatars({ people, size = 30 }: { people: readonly Participant[]; size?: number }) {
  const shown = people.slice(0, 3);
  if (shown.length <= 1) {
    const p = shown[0];
    return p ? <SenderAvatar person={p} size={size} /> : <PersonAvatar initial="?" hue="gray" size={size} />;
  }
  return (
    <span className="relative flex flex-shrink-0 items-center" style={{ width: size, height: size }} aria-hidden="true">
      {shown.map((p, i) => (
        <span key={p.address || i} className="absolute rounded-full ring-2 ring-[var(--paper)]" style={{ left: (i * (size - 20)) / (shown.length - 1) }}>
          <PersonAvatar initial={p.me ? 'Y' : displayName(p).charAt(0).toUpperCase()} hue={(p.hue ?? 'gray') satisfies Hue} size={20} />
        </span>
      ))}
    </span>
  );
}

/** The sender's avatar, which is also where the checkbox shows (Lead). */
const AVATAR = 34;
const TIME = 'flex-shrink-0 whitespace-nowrap text-xs tabular-nums text-[var(--ink-2)]';
const PILL = 'flex-shrink-0 whitespace-nowrap rounded-full bg-[var(--paper-3)] px-1.5 text-[11px] leading-[18px] text-[var(--ink-2)]';

/** How long a pointer or the focus rests on a row before its thread is fetched ahead. */
const INTENT_MS = 120;

/** Fetches the row's thread once the pointer or the focus has rested on it. */
function useIntent(thread: string) {
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const cancel = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
  };
  useEffect(() => cancel, []);
  const begin = () => {
    cancel();
    timer.current = setTimeout(() => useMailStore.getState().prefetch(thread), INTENT_MS);
  };
  return { onPointerEnter: begin, onPointerLeave: cancel, onFocus: begin, onBlur: cancel };
}

/** The checkbox over the row's left edge, and the clicks on the row that select it. */
function useRowSelection(row: Row, order: RefObject<readonly string[]>, phone: boolean, selectable: boolean) {
  const selected = useMailSelectionStore((s) => s.ids.includes(row.id));
  const any = useMailSelectionStore((s) => s.ids.length > 0);
  const selecting = useMailSelectionStore((s) => s.selecting);
  const pick = (event: { shiftKey: boolean }) => {
    const store = useMailSelectionStore.getState();
    if (event.shiftKey) store.range(order.current, row.id);
    else store.toggle(row.id);
  };
  /** A click on the row's link that selects instead of opening it. */
  const onClick = (event: MouseEvent<HTMLElement>) => {
    if (!selectable) return;
    if (event.shiftKey || event.ctrlKey || event.metaKey || (phone && selecting)) {
      event.preventDefault();
      pick(event);
    }
  };
  const boxes = selectable && (phone ? selecting : true);
  return { selected, any: any || (phone && selecting), boxes, pick, onClick };
}

/** Whether the row's tray shows: while the pointer is on it (also when the list moved it there, lib/rowHover), or the keyboard focus (not a click's focus, which stays on the open row) is inside it. */
function useHot(thread: string, phone: boolean) {
  const pointer = useRowHovered(thread);
  const [keys, setKeys] = useState(false);
  if (phone) return { hot: false, props: {} };
  return {
    hot: pointer || keys,
    props: {
      onPointerEnter: () => enterRow(thread),
      onPointerLeave: () => leaveRow(thread),
      onFocus: (event: FocusEvent<HTMLElement>) => setKeys(event.target.matches(':focus-visible')),
      onBlur: (event: FocusEvent<HTMLElement>) => {
        if (!(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) setKeys(false);
      },
    },
  };
}

/** The selection's look in the avatar's place: an empty ring, or once picked the coral disc with a check. */
function PickMark({ selected, size }: { selected: boolean; size: number }) {
  return (
    <span aria-hidden="true" className={`pointer-events-none absolute inset-0 flex items-center justify-center rounded-full ${selected ? 'bg-[var(--coral-strong)] text-white' : 'bg-[var(--paper)] shadow-[inset_0_0_0_1.5px_var(--line-2)]'}`} style={{ width: size, height: size }}>
      {selected ? <ChromeIcon name="check" size={Math.round(size * 0.5)} aria-hidden="true" /> : null}
    </span>
  );
}

/**
 * The row's start, which is also its checkbox: the sender's avatar (Compact: the unread dot), and in its place the checkbox, a ring of the same size (on a desktop while the pointer is on it or the keyboard is on the checkbox, always once something is selected; on a phone in Select mode). No room is kept for the checkbox beside the avatar, so the rows, the Updates row and the headings share one left edge.
 */
function Lead({ row, unread, boxes, any, selected, subject, compact, onPick }: { row: Row; unread: boolean; boxes: boolean; any: boolean; selected: boolean; subject: string; compact: boolean; onPick: (event: MouseEvent<HTMLInputElement>) => void }) {
  const size = compact ? 18 : AVATAR;
  // What the checkbox takes the place of: the avatar, or in Compact the unread dot.
  const face = compact ? <span aria-hidden="true" className="h-2 w-2 rounded-full" style={{ background: unread ? 'var(--coral)' : 'transparent' }} /> : <Avatars people={row.participants} size={AVATAR} />;
  if (!boxes) return <span className="flex flex-shrink-0 items-center" data-lead="">{face}</span>;
  const shown = any || selected;
  return (
    <span className={`group/pick relative flex flex-shrink-0 items-center justify-center ${compact ? 'w-8 self-stretch' : ''}`} data-lead="">
      <span className={`flex ${shown ? 'invisible' : 'group-hover/pick:invisible group-has-[:focus-visible]/pick:invisible'}`}>{face}</span>
      <span className={`absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 ${shown ? '' : 'opacity-0 group-hover/pick:opacity-100 group-has-[:focus-visible]/pick:opacity-100'}`} style={{ width: size, height: size }}>
        <input
          type="checkbox"
          aria-label={`Select ${subject}`}
          checked={selected}
          onChange={() => undefined}
          onClick={(event) => {
            event.stopPropagation();
            onPick(event);
          }}
          data-testid="row-select"
          className="peer absolute inset-0 m-0 h-full w-full cursor-pointer appearance-none rounded-full outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:ring-offset-1 focus-visible:ring-offset-[var(--paper)]"
        />
        <PickMark selected={selected} size={size} />
      </span>
    </span>
  );
}

/** The row's end: the time on top (after the unread dot), then the paperclip and a kept star, each in its own place on every row so they line up down the list. */
function Meta({ row, when, compact, unread }: { row: Row; when: string; compact: boolean; unread: boolean }) {
  const clip = row.hasAttachments ? (
    <span role="img" aria-label="Has an attachment" title="Has an attachment" data-testid="row-attach" className="flex text-[var(--ink-2)]">
      <ChromeIcon name="paperclip" size={13} aria-hidden="true" />
    </span>
  ) : null;
  const star = row.flagged ? (
    <span role="img" aria-label="Starred" title="Starred" className="flex text-[var(--ink)]" data-testid="row-starred">
      <LineIcon name="star" size={13} inherit on />
    </span>
  ) : null;
  if (compact) {
    return (
      <span className="flex flex-shrink-0 items-center gap-1.5">
        <span className="flex w-[30px] items-center justify-end gap-1">{star}{clip}</span>
        <span data-time="" className={`${TIME} min-w-[44px] text-right`}>{when}</span>
      </span>
    );
  }
  return (
    <span className="flex flex-shrink-0 flex-col items-end justify-center self-stretch">
      <span className="flex items-center gap-1.5">
        {/* Unread: the coral dot before the time (the avatar's side is the checkbox's). */}
        {unread ? <span aria-hidden="true" data-testid="row-unread" className="h-2 w-2 flex-shrink-0 rounded-full bg-[var(--coral)]" /> : null}
        <span data-time="" className={`${TIME} leading-[18px]`}>{when}</span>
      </span>
      <span className="flex h-[17px] items-center gap-1">{star}{clip}</span>
    </span>
  );
}

/** Memoised: opening a thread changes `current` on two rows only, and the other forty-eight keep their drawing. */
export const ThreadRow = memo(function ThreadRow({ row, href, current, today, order, selectable, phone, place }: { row: Row; href: string; current: boolean; today: string; order: RefObject<readonly string[]>; selectable: boolean; phone: boolean; place?: Place }) {
  const intent = useIntent(row.id);
  const context = useThreadMenu(row, href, today, phone, place);
  const subject = subjectOf(row.subject);
  const aiLine = row.aiLine;
  const choose = useRowSelection(row, order, phone, selectable);
  const quiet = row.chip === 'updates';
  const unread = row.unread && !quiet;
  const tag = useMailAccountsStore(useShallow((s) => rowAccountTag(s.accounts, row.account)));
  const compact = useMailPrefs((s) => s.listDensity === 'compact') && !phone;
  const { hot, props: hotProps } = useHot(row.id, phone);
  const self = useRef<HTMLLIElement>(null);
  const swipes = useRowSwipes(row, place, context.openPick, () => self.current);
  // The tray takes the end of the row while it shows, and the time with the paperclip goes; the row's tooltip says the date in full. The open thread's row has it too.
  const tray = !phone && (hot || context.isOpen);
  const lit = current || choose.selected || context.isOpen;
  const fullWhen = row.snoozedUntil ? snoozeUntilLabel(row.snoozedUntil, today) : messageWhen(row.lastDate, today);
  const when = row.snoozedUntil ? snoozeUntilLabel(row.snoozedUntil, today) : rowTime(row.lastDate, today);
  const fill = current ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_1px_var(--coral-line)]' : choose.selected ? 'bg-[var(--coral-soft)]' : context.isOpen ? 'shadow-[inset_0_0_0_1px_var(--coral-line)]' : phone ? '' : 'hover:bg-[var(--hover)]';
  // The hairline between rows starts where the words do, and steps aside for a lit or hovered row so its rounded fill stands free inside the card.
  const rule = `before:pointer-events-none before:absolute before:right-3 before:top-0 before:h-px before:bg-[var(--line)] first:before:hidden data-[lit]:before:hidden [li[data-lit]+&]:before:hidden ${phone ? 'before:left-[52px]' : compact ? 'before:left-8 hover:before:hidden [li:hover+&]:before:hidden' : 'before:left-[56px] hover:before:hidden [li:hover+&]:before:hidden'}`;
  const pick = (event: MouseEvent<HTMLInputElement>) => choose.pick(event);
  const lead = <Lead row={row} unread={unread} boxes={choose.boxes} any={choose.any} selected={choose.selected} subject={subject} compact={compact} onPick={pick} />;
  // The checkbox cannot be inside the link, so when it can show the lead stands before the link with the link's gap after it; else it is the link's first part.
  const inset = compact ? '' : phone ? 'pl-2' : 'pl-2.5';
  const gap = compact ? '' : phone ? 'pr-2.5' : 'pr-3';
  const merged = {
    onPointerEnter: () => {
      intent.onPointerEnter();
      hotProps.onPointerEnter?.();
    },
    onPointerLeave: () => {
      intent.onPointerLeave();
      hotProps.onPointerLeave?.();
    },
    onFocus: (event: FocusEvent<HTMLElement>) => {
      intent.onFocus();
      hotProps.onFocus?.(event);
    },
    onBlur: (event: FocusEvent<HTMLElement>) => {
      intent.onBlur();
      hotProps.onBlur?.(event);
    },
  };
  return (
    <li
      ref={self}
      className={`group relative rounded-[calc(var(--radius-list)-4px)] ${fill} ${rule}`}
      data-testid="thread-row"
      data-thread={row.id}
      data-chip={row.chip}
      data-selected={choose.selected ? 'true' : undefined}
      data-unread={row.unread ? '' : undefined}
      data-lit={lit ? '' : undefined}
      {...merged}
      {...context.triggerProps}
      {...dragSourceProps({ kind: 'thread', thread: { id: row.id, account: row.account, subject, folders: row.folders, inbox: row.inbox, chip: row.chip, home: row.home } })}
    >
      <SwipeRow disabled={!phone} start={swipes.start} end={swipes.end} className="rounded-[inherit]">
        <div className="flex items-stretch">
          {choose.boxes ? <span className={`flex flex-shrink-0 items-center ${inset} ${gap}`}>{lead}</span> : null}
          <AppLink
            href={href}
            aria-current={current ? 'true' : undefined}
            title={fullWhen}
            onClick={choose.onClick}
            className={`flex min-w-0 flex-1 items-center rounded-[inherit] outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)] ${choose.boxes ? '' : inset} ${compact ? 'h-9 gap-2.5 pr-3' : phone ? 'gap-2.5 py-2.5 pr-3' : 'gap-3 py-2 pr-3'}`}
          >
            {choose.boxes ? null : lead}
            {compact ? (
              <span data-words="" className="flex min-w-0 flex-1 items-center gap-[7px]">
                <span title={row.who} className={`w-[150px] flex-shrink-0 truncate text-sm ${unread ? 'font-semibold' : 'font-medium'} text-[var(--ink)]`}>{row.who}</span>
                {row.count > 1 ? <span aria-label={`${row.count} messages`} className={COUNT}>{row.count}</span> : null}
                <span className="min-w-0 flex-1 truncate text-[13.5px]">
                  <span className={unread ? 'text-[var(--ink)]' : 'text-[var(--ink-2)]'}>{subject}</span>
                  {aiLine ? (
                    <>
                      {' '}
                      <AiInline as="span" label="In it" about={false} className="text-[13px]" testId="row-ai-line">
                        {aiLine.text}
                      </AiInline>
                    </>
                  ) : row.snippet ? (
                    <span className="text-[var(--ink-2)] opacity-80"> — {row.snippet}</span>
                  ) : null}
                </span>
                {row.noReply ? <span className={PILL} data-testid="row-noreply">No reply yet</span> : null}
                {tag && compactTag(tag.short) ? (
                  <span title={`In ${tag.full}`} className={PILL} data-testid="row-account">
                    {compactTag(tag.short)}
                  </span>
                ) : null}
              </span>
            ) : (
              <span data-words="" className="flex min-w-0 flex-1 flex-col">
                <span className="flex min-w-0 items-center gap-[7px]">
                  <span className={`truncate text-sm leading-5 ${unread ? 'font-semibold' : 'font-medium'} text-[var(--ink)]`}>{row.who}</span>
                  {row.count > 1 ? <span aria-label={`${row.count} messages`} className={COUNT}>{row.count}</span> : null}
                  {row.noReply ? <span className={PILL} data-testid="row-noreply">No reply yet</span> : null}
                  {tag ? (
                    <span title={`In ${tag.full}`} className={`ml-auto min-w-0 flex-shrink truncate ${PILL}`} data-testid="row-account">
                      {tag.short}
                    </span>
                  ) : null}
                </span>
                {/* The subject, then the start of the text on a line of its own in the muted ink. */}
                <span className={`truncate text-[13.5px] leading-[18px] ${unread ? 'text-[var(--ink)]' : 'text-[var(--ink-2)]'}`}>
                  {subject}
                </span>
                {aiLine ? (
                  <AiInline as="span" label="In it" about={false} lines={1} className="mt-0.5 self-start text-[13px] leading-[18px]" testId="row-ai-line">
                    {aiLine.text}
                  </AiInline>
                ) : row.snippet ? (
                  <span className="truncate text-[13px] leading-[18px] text-[var(--ink-2)]">{row.snippet}</span>
                ) : null}
              </span>
            )}
            {tray ? null : <Meta row={row} when={when} compact={compact} unread={unread && !compact} />}
          </AppLink>
          {tray ? <RowTray row={row} place={place} subject={subject} openPick={context.openPick} onMenu={(button) => context.open(button)} /> : null}
        </div>
      </SwipeRow>
      {context.menu}
    </li>
  );
});
