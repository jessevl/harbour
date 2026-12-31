/**
 * @file ThreadList.tsx
 * @description The list column of a box or a folder: the Updates view's way back to the Inbox over its rows (on a phone the band holds the box button), over a folder its head (FolderHead), then the rows in the density of Settings › Mail list (the Inbox leads with its one Updates row when anything is under Updates (rules decide what is; the row opens `/mail/updates`), then "No reply yet", the sent threads a reminder found unanswered in the last 7 days, then "Back from snooze", the threads woken in the last 24 hours) under Today, This week and Earlier, and a plain end. A view seen before shows its rows at once; a new one shows placeholder rows if nothing came within 200 ms. No counts, and Updates stays quiet. A long list loads the next page when asked. A list that could not be loaded says so with Try again and is tried again by itself every minute while it stays failed. J and K move to the next and previous row in the order shown; with nothing open they start from the last thread read in this list (or the row now in its place), not from the top; X, Shift+X, Ctrl/Cmd+A and Escape select, extend, select all and clear, except on the compose screen's Inbox, which is for reading.
 * Used by: the mail page (desktop and the phone's Mail tab) and the compose screen (the Inbox beside the mail, without the band and the Updates row).
 */
import { memo, useEffect, useLayoutEffect, useMemo, useRef, type ReactNode } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { useNavigate } from '@tanstack/react-router';
import { boxViewLabel, folderLabel, groupRows, isUpdates, neighbour, threadPath } from '@/lib/mailSelect';
import { stepFrom, type ListPosition } from '@/lib/mailFlow';
import { placeOf } from '@/lib/mailSelection';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { ChromeIcon } from '@frameer/components';
import { useUIStore } from '@/stores/uiStore';
import { stageScroll } from '@frameer/shell/parts';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { useMailStore, type MailView } from '@/stores/mailStore';
import { FolderHead } from './FolderHead';
import { PlaceholderRows } from './Late';
import { ListEnd } from './ListEnd';
import { ThreadRow } from './ThreadRow';
import { TryAgain } from './TryAgain';
import { UpdatesHead, UpdatesRow } from './UpdatesRow';
import { useToday } from '@/lib/useToday';
import { followPointer } from '@/lib/rowHover';
import { useShortcut } from '@/lib/shortcuts';
import { PHONE_STICKY, usePhoneSticky } from '@/ui/usePhoneSticky';

/** A phone's mail views keep 12 px at the sides (16 on a desktop), so the rows have the width. */
const PHONE_SIDES = 'px-3';

/** On a phone the list's band stays under the header (sticky offsets count the scroller's own top padding, hence the difference) as the rows pass beneath it, on the header's own material (the shell draws it behind both, once rows scroll under; `--phone-sticky` tells it the band's height). */
const PHONE_BAND = `${PHONE_STICKY} -mx-3 ${PHONE_SIDES}`;

/** On a phone, which box or folder the list shows, at the start of the list's band; it is the button that opens the boxes and folders sheet (Sent, Drafts, Archive, Scheduled, the accounts' folders). */
function PhoneBox({ label }: { label: string }) {
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  return (
    <button
      type="button"
      aria-haspopup="dialog"
      aria-label={`${label}, change box or folder`}
      onClick={() => setDrawerOpen(true)}
      className="-ml-2 inline-flex h-11 flex-shrink-0 items-center gap-1 rounded-full px-2 text-[15px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      data-testid="phone-box"
    >
      {label}
      <ChromeIcon name="chevronDown" size={14} />
    </button>
  );
}

/** How often a list that could not be loaded is asked for again, as its words promise. */
const RETRY_MS = 60_000;

/** "Your mail could not be loaded" with Try again; while it shows, the list is asked for again every minute. */
function LoadFailed() {
  useEffect(() => {
    const timer = setInterval(() => void useMailStore.getState().refresh(), RETRY_MS);
    return () => clearInterval(timer);
  }, []);
  return (
    <TryAgain testId="list-failed" onRetry={() => void useMailStore.getState().refresh()}>
      Your mail could not be loaded. It tries again in a minute.
    </TryAgain>
  );
}

/** Memoised: the page draws again for every change of the open thread, and the list has fifty rows to compare. */
export const ThreadList = memo(function ThreadList({ view, openId, phone, tools = true, head, away = false }: { view: MailView; openId: string | null; phone: boolean; tools?: boolean; head?: ReactNode; away?: boolean }) {
  // Only what the list draws: opening a thread changes the store's detail, not these, so the rows are not drawn again.
  const { rows, loaded, failed, forbidden, next, loadingMore, updates } = useMailStore(useShallow((s) => ({ rows: s.rows, loaded: s.loaded, failed: s.failed, forbidden: s.forbidden, next: s.next, loadingMore: s.loadingMore, updates: s.updates })));
  const navigate = useNavigate();
  const today = useToday();

  const selectable = !phone && tools;
  // A plain string, so the memoised rows only draw again when the place changes.
  const place = useMailAccountsStore((s) => placeOf(view, Object.values(s.folders).flat()));
  const folderName = useMailAccountsStore((s) => {
    if (view.kind !== 'folder') return '';
    const found = Object.values(s.folders).flat().find((f) => f.id === view.folder);
    return found ? folderLabel(found) : 'Folder';
  });
  const selected = useMailSelectionStore((s) => s.ids.length);
  // Threads that woke in the last 24 hours lead the Inbox under their own heading; Updates has its own view.
  const inbox = view.kind === 'box' && view.box === 'inbox' && view.chip === 'inbox';
  const updatesView = isUpdates(view);
  const sections = useMemo(() => {
    const quiet = inbox ? rows.filter((r) => r.noReply) : [];
    const woke = inbox ? rows.filter((r) => r.woke && !r.noReply) : [];
    const led = new Set([...quiet, ...woke].map((r) => r.id));
    return [
      ...(quiet.length > 0 ? [{ id: 'noreply' as const, label: 'No reply yet', rows: quiet }] : []),
      ...(woke.length > 0 ? [{ id: 'woke' as const, label: 'Back from snooze', rows: woke }] : []),
      ...groupRows(led.size > 0 ? rows.filter((r) => !led.has(r.id)) : rows, today),
    ];
  }, [rows, inbox, today]);
  // A stable array, so the memoised rows do not see a new prop on every render.
  const order = useMemo(() => sections.flatMap((section) => section.rows.map((r) => r.id)), [sections]);
  const orderKey = order.join(',');
  // The rows read the order when a click needs it, from a ref: a new array on every change of the list would draw all fifty memoised rows again for one row that left.
  const orderRef = useRef<readonly string[]>(order);
  useEffect(() => {
    orderRef.current = order;
  }, [order]);
  useEffect(() => {
    if (tools) useMailSelectionStore.getState().prune(orderKey === '' ? [] : orderKey.split(','));
  }, [tools, orderKey]);
  // Another row may lie under a mouse that did not move: its hover buttons show at once.
  useLayoutEffect(followPointer, [orderKey]);

  /** The row the keys act on: the one with the focus, else the open thread. */
  const cursor = (): string | null => document.activeElement?.closest('[data-thread]')?.getAttribute('data-thread') ?? openId;
  const selection = useMailSelectionStore.getState;
  useShortcut('mail.select', selectable ? () => { const id = cursor(); if (id) selection().toggle(id); } : null);
  useShortcut('mail.selectRange', selectable ? () => { const id = cursor(); if (id) selection().range(order, id); } : null);
  useShortcut('mail.selectAll', selectable ? () => selection().selectAll(order) : null);
  // A menu that is open takes Escape first.
  useShortcut('mail.clearSelection', selectable && selected > 0 ? () => { if (!document.querySelector('[role=menu]')) selection().clear(); } : null);

  // The last thread open in this list and its place, so J and K go on from there once nothing is open.
  const listKey = view.kind === 'box' ? `box:${view.box}:${view.chip}` : `folder:${view.folder}`;
  const last = useRef<ListPosition | null>(null);
  useEffect(() => {
    const index = openId ? order.indexOf(openId) : -1;
    if (openId && index >= 0) last.current = { list: listKey, id: openId, index };
  }, [openId, order, listKey]);
  const step = (direction: 1 | -1) => {
    const shown = order.map((id) => ({ id }));
    const from = last.current?.list === listKey ? last.current : null;
    const id = openId ? neighbour(shown, openId, direction) : stepFrom(shown, from, direction);
    if (id) void navigate({ to: threadPath(view, id) });
  };
  useShortcut('mail.next', phone ? null : () => step(1));
  useShortcut('mail.prev', phone ? null : () => step(-1));
  const band = useRef<HTMLDivElement>(null);
  // A list kept under an open thread (`away`) no longer sets the band's height (the thread's header has no band under it), and its sticky band is not drawn: it would sit over the thread.
  usePhoneSticky(band, phone && tools && !away);

  if (forbidden) return <p className="px-4 py-6 text-sm text-[var(--ink-2)]">Mail is for the adults of the household.</p>;
  return (
    <section aria-label={view.kind === 'box' ? boxViewLabel(view) : folderName} {...stageScroll} className={`h-full min-h-0 ${phone ? 'block pt-[var(--phone-top)] [&>*+*]:mt-1' : 'flex flex-col gap-2.5 pt-4'} overflow-y-auto ${phone ? PHONE_SIDES : 'px-4'} ${selected > 0 ? 'pb-48' : phone ? 'pb-[var(--phone-bottom)]' : 'pb-24'}`} data-own-scroll={phone ? '' : undefined} data-testid="thread-list">
      {phone ? head : null}
      {tools && (phone || updatesView) ? (
        <div ref={band} className={`flex items-center gap-2 ${phone ? PHONE_BAND : ''} ${away ? 'invisible' : ''}`}>
          {updatesView ? <UpdatesHead phone={phone} /> : <PhoneBox label={view.kind === 'folder' ? folderName : boxViewLabel(view)} />}
        </div>
      ) : null}
      {view.kind === 'folder' ? <FolderHead folder={view.folder} /> : null}
      {!loaded ? (
        <PlaceholderRows label="Loading your mail" />
      ) : failed ? (
        <LoadFailed />
      ) : (
        <>
          {tools && inbox && updates ? <UpdatesRow summary={updates} phone={phone} /> : null}
          {sections.map((section) => (
            <div key={section.id} className="flex flex-col gap-1.5" data-testid={`section-${section.id}`}>
              {/* The heading starts where the avatars do: the card's hairline and padding, then the row's inset (ThreadRow). */}
              <h2 className={`${phone ? 'pl-[13px] pt-0' : 'pl-[15px] pt-1.5'} pr-0.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]`}>{section.label}</h2>
              <ul className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-1">
                {section.rows.map((row) => (
                  <ThreadRow key={row.id} row={row} href={threadPath(view, row.id)} current={row.id === openId} today={today} order={orderRef} selectable={tools} phone={phone} place={place} />
                ))}
              </ul>
            </div>
          ))}
          {next ? (
            <button type="button" disabled={loadingMore} onClick={() => void useMailStore.getState().loadMore()} className="h-9 self-center rounded-full border border-[var(--line-2)] px-4 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
              {loadingMore ? 'Loading…' : 'Show older mail'}
            </button>
          ) : (
            <ListEnd where={view.kind === 'box' ? view : { kind: 'folder' }} empty={rows.length === 0} />
          )}
        </>
      )}
    </section>
  );
});
