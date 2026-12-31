/**
 * @file mailStore.ts
 * @description The Mail section's state: the list on screen (a box of All accounts, the Inbox without Updates with what its Updates row says, Updates alone, or a folder), the thread open beside it with its messages and findings, and the actions on both: Archive, moves to a folder, Spam, Trash, Updates or back to the Inbox (with "Always for this sender"), the star, read or unread, mute, and Block sender. A view or a thread seen before in the session shows at once from memory (mailMemory: the last 12 views, the last 30 threads) while the server is asked again behind it; a list never blanks to load. A row hovered, a route preloaded and the thread under the open one are fetched ahead. Archive, Snooze, moves out of the list (their toast is up before the server answers, and Undo waits for that answer), Move to Home mailbox, the star and read or unread are optimistic: the change shows at once, the server makes it at the provider, and a failure puts things back as they were. Archive, every move (a folder, the Inbox, Spam, Trash), Snooze, Move to Home mailbox, Block sender (Undo also deletes its rule) and a mute that takes the row off the list offer Undo in their toast; Undo of a move puts the thread back where it came from (lib/mailFlow `returnTarget`). Every action that takes a thread out of the list tells the page (mailLeave), which opens the next one. Findings are acted on through mailFindings. A list read before such an action was done does not put the row back (mailGoing). Realtime (`mail/<account>`) reloads the list and the open thread and drops the device's copies of removed threads. Offline, a list shows its first page from the device and a thread opened before opens from it (sync/mail/deviceMail.ts, sealed); Archive, put back, move, the star and read or unread are queued and shown as done (sync/mail/mailQueue.ts); Move to the Home mailbox, Snooze, Wake now, mute and a move to or from Updates say "Needs a connection". Show older mail that fails says so. The provider is the truth: online, the server's answer always replaces the device's copy.
 * Used by: the mail page, the thread view, the pane, the phone's Mail tab and the mail routes' loaders.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { toastError, toastSuccess, useToastStore } from '@frameer/components';
import { blockSender, deleteRule, getBody, getBox, getDriftUrl, getFolderThreads, getThread, moveThreadHome, subscribeMail, threadAction, undoThreadHome } from '@/api/mailApi';
import type { BlockTarget } from '@/lib/mailBlock';
import type { Box, BoxAnswer, ChipFilter, DriftCopy, ThreadDetail, ThreadRow, UpdatesSummary } from '@/api/mailTypes';
import { insertThread, withoutThread } from '@/lib/mailSelect';
import { returnTarget, type MoveTarget } from '@/lib/mailFlow';
import { responseStatus } from '@/api/calendarApi';
import { isNetworkError } from '@/sync/engine/utils';
import { afterPaint } from '@/lib/afterPaint';
import { markLeaving } from '@/lib/leaving';
import { whenIdle } from '@/lib/whenIdle';
import { dropThreads, loadBoxAnswer, loadThread, saveBox, saveThread } from '@/sync/mail/deviceMail';
import { applyMailQueue, applyMailQueueDetail, onMailOpSent, pendingMailOps, sendOrQueue, type MailQueueAction, type QueueView } from '@/sync/mail/mailQueue';
import { useAuthStore } from './authStore';
import { Lru, patchDetail, patchRow, patchRows, Pending, reuseRows, type RowPatch } from './mailMemory';
import { MAIL_NEEDS_CONNECTION, needsConnection, useMailOffline } from './mailOffline';
import { findingActions } from './mailFindings';
import { going, sameList, type AskedAnswer } from './mailGoing';
import { threadsLeave } from './mailLeave';
import { useMailAccountsStore } from './mailAccountsStore';

export type MailView = { kind: 'box'; box: Box; chip: ChipFilter } | { kind: 'folder'; folder: string };

export type { MoveTarget };

/** Undo of a move to the Home mailbox: the originals come back from Trash, and the list is read again. */
async function undoHome(thread: string, undo: string): Promise<void> {
  try {
    await undoThreadHome(thread, undo);
  } catch {
    toastError('That could not be undone. The conversation is still in the Home mailbox.');
    return;
  }
  await useMailStore.getState().refresh();
}

const MOVE_WORDS = { inbox: 'Moved to the Inbox', spam: 'Moved to Spam', trash: 'Moved to Trash' } as const;

/** How many views and threads memory keeps. */
export const KEPT_VIEWS = 12;
export const KEPT_THREADS = 30;

interface MailState {
  view: MailView | null;
  rows: ThreadRow[];
  /** What the Inbox's Updates row says; null on any other list, or with nothing under Updates. */
  updates: UpdatesSummary | null;
  next: string;
  loaded: boolean;
  failed: boolean;
  forbidden: boolean;
  loadingMore: boolean;
  detail: ThreadDetail | null;
  detailId: string | null;
  detailFailed: boolean;
  /** The person's Drift address; empty hides Add to Drift. */
  drift: string;
  /** Finding ids with an action in flight. */
  busy: string[];

  /** Shows a box or a folder: what memory has at once, then the server's answer. */
  show: (view: MailView) => Promise<void>;
  /** Fetches a view's first page into memory, unless memory has it or it is on its way. */
  prefetchView: (view: MailView) => void;
  /** Fetches a thread into memory, unless memory has it or it is on its way. */
  prefetch: (thread: string) => void;
  refresh: () => Promise<void>;
  loadMore: () => Promise<void>;
  open: (thread: string | null) => Promise<void>;
  /** Marks the person's own reading: the rows are read again so the unread dot goes. */
  touched: () => void;
  archive: (thread: string) => Promise<void>;
  unarchive: (thread: string) => Promise<void>;
  /** Moves the thread to the provider's snooze folder until `until` (an ISO time with an offset); `words` is what the toast says ("tomorrow 07:30"). Undo wakes it. */
  snooze: (thread: string, until: string, words: string) => Promise<void>;
  /** Wakes a snoozed thread now. */
  unsnooze: (thread: string) => Promise<void>;
  /** Moves the thread out of the list at once; a failure puts it back. */
  /** A move offers Undo, which puts the thread back where it came from (returnTarget); `quiet` (the Undo itself) says nothing. */
  move: (thread: string, target: MoveTarget, options?: { quiet?: boolean }) => Promise<void>;
  /** Puts the thread under Updates or back in the Inbox by hand; `always` also makes a rule for its sender. Resolves false when it was not done (it says why itself). */
  moveChip: (thread: string, chip: ChipFilter, always: boolean) => Promise<boolean>;
  /** Stars or unstars, marks read or unread, at the provider: at once on screen, put back on a failure. */
  setFlags: (thread: string, flags: { flagged?: boolean; seen?: boolean }) => Promise<void>;
  /** Moves the thread into the Home mailbox (the originals go to Trash, later replies stay): out of the list at once, put back on a failure; the toast offers Undo. */
  moveHome: (thread: string) => Promise<void>;
  /** Block sender: the thread goes to Spam at once and a rule sends the sender's later mail there (it needs a connection); Undo deletes the rule and puts the thread back where it came from. */
  block: (thread: string, sender: BlockTarget) => Promise<void>;
  /** Mutes or unmutes (Harbour only, so it needs a connection); when that takes the row off the list on screen (a muted thread is under Updates), the toast offers Undo. */
  setMuted: (thread: string, muted: boolean) => Promise<void>;
  accept: (finding: string, response?: 'accepted' | 'tentative' | 'declined') => Promise<void>;
  /** Adds the picked events of a calendar-file finding to a calendar ("" is Family); nothing is added without this call. */
  acceptIcs: (finding: string, picks: readonly string[], calendar: string) => Promise<void>;
  dismiss: (finding: string) => Promise<void>;
  undoFinding: (finding: string) => Promise<void>;
  /** Add to Drift: copies the text for Drift. Resolves with the text and Drift’s address, or null when the server refused. */
  copyForDrift: (finding: string) => Promise<DriftCopy | null>;
  /** Follows the topics of these accounts until the returned function runs. */
  start: (accounts: readonly string[]) => () => void;
}

const viewKey = (view: MailView): string => (view.kind === 'box' ? `box:${view.box}:${view.chip}` : `folder:${view.folder}`);

const queueView = (view: MailView): QueueView => (view.kind === 'box' ? { kind: 'box', box: view.box } : { kind: 'folder', folder: view.folder });

const views = new Lru<{ view: MailView; rows: ThreadRow[]; next: string; updates: UpdatesSummary | null }>(KEPT_VIEWS);
const threads = new Lru<ThreadDetail>(KEPT_THREADS);
const pending = new Pending();
const listsOnTheirWay = new Map<string, Promise<AskedAnswer>>();
const threadsOnTheirWay = new Map<string, Promise<ThreadDetail>>();

/** Shares one request per key while it runs; `join: false` asks again (after an action, the old answer is stale). */
function once<T>(running: Map<string, Promise<T>>, key: string, join: boolean, ask: () => Promise<T>): Promise<T> {
  const current = join ? running.get(key) : undefined;
  if (current) return current;
  const asked = ask();
  running.set(key, asked);
  const done = () => {
    if (running.get(key) === asked) running.delete(key);
  };
  asked.then(done, done);
  return asked;
}

let loadToken = 0;
let openToken = 0;
/** Counts the sessions: an answer asked for in an earlier one is not kept. */
let session = 0;

/** A page of a list, with the moment it was asked for: a thread that was still leaving then may be in it (mailGoing). */
const fetchList = async (view: MailView, before: string): Promise<AskedAnswer> => {
  const asked = going.stamp();
  const answer: BoxAnswer = await (view.kind === 'box' ? getBox(view.box, view.chip, before) : getFolderThreads(view.folder, before));
  return { ...answer, asked };
};
const fetchFirst = (view: MailView, join: boolean) => once(listsOnTheirWay, viewKey(view), join, () => fetchList(view, ''));
/** Asks for the newest message's body without reading it (`peek`), so the server's cache holds it when the thread opens: the first body costs a round trip to the provider, and a hover is the moment to pay it. The answer is dropped. Skipped when the browser asks to save data. */
function warmNewestBody(detail: ThreadDetail): void {
  const newest = detail.messages[detail.messages.length - 1];
  if (!newest || (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData) return;
  getBody(newest.id, { peek: true, theme: 'light' }).catch(() => undefined);
}

const fetchDetail = (thread: string, join: boolean) =>
  once(threadsOnTheirWay, thread, join, async () => {
    const mine = session;
    const detail = await getThread(thread);
    if (mine === session) threads.set(thread, detail);
    return detail;
  });

export const useMailStore = create<MailState>()(
  devtools(
    (set, get) => {
      const refresh = async (join = false) => {
        const view = get().view;
        if (!view) return;
        const mine = loadToken;
        try {
          const answer = await fetchFirst(view, join);
          const ops = await pendingMailOps().catch(() => []);
          if (mine !== loadToken) return;
          const listed = going.rows(answer.threads, view, answer.asked);
          whenIdle(() => void saveBox(viewKey(view), { rows: listed, next: answer.next, ...(answer.updates ? { updates: answer.updates } : {}) }), 500);
          set({ rows: reuseRows(get().rows, pending.rows(applyMailQueue(listed, ops, queueView(view)))), next: answer.next, updates: answer.updates ?? null, loaded: true, failed: false, forbidden: false }, false, 'refreshed');
        } catch (error) {
          if (mine !== loadToken) return;
          if (responseStatus(error) === 403) set({ rows: [], loaded: true, forbidden: true }, false, 'forbidden');
          else set({ loaded: true, failed: get().rows.length === 0 }, false, 'failed');
        }
      };

      /** A list's first page from the device, shown at once; the server's answer replaces it, and a server that cannot be reached leaves it. */
      const fromDevice = async (view: MailView) => {
        const mine = loadToken;
        const [held, ops] = await Promise.all([loadBoxAnswer(viewKey(view)), pendingMailOps().catch(() => [])]);
        const s = get();
        if (!held || mine !== loadToken || (s.loaded && !s.failed)) return;
        set({ rows: pending.rows(applyMailQueue(going.rows(held.threads, view), ops, queueView(view))), next: held.next, updates: held.updates ?? null, loaded: true, failed: false, forbidden: false }, false, 'show/device');
      };

      /** Runs a write that may wait: it is made now, or queued when there is no connection. */
      const act = async (thread: string, action: MailQueueAction): Promise<void> => {
        await sendOrQueue(thread, action);
      };

      const loadDetail = async (thread: string, quiet: boolean) => {
        const mine = ++openToken;
        if (!quiet) {
          const kept = threads.get(thread);
          set({ detailId: thread, detail: kept ? pending.detail(kept) : null, detailFailed: false }, false, kept ? 'opening/kept' : 'opening');
        }
        try {
          const detail = await fetchDetail(thread, !quiet);
          whenIdle(() => void saveThread(detail), 500);
          if (mine === openToken) {
            useMailOffline.getState().setMissing(null);
            set({ detail: pending.detail(detail), detailId: thread, detailFailed: false }, false, 'opened');
          }
        } catch (error) {
          if (mine !== openToken || quiet) return;
          // A thread kept in memory stays on screen through a passing failure; one that is gone says so.
          if (responseStatus(error) === 404) {
            threads.delete(thread);
            void dropThreads([thread]);
            set({ detail: null, detailFailed: true }, false, 'openFailed');
          } else if (!get().detail) {
            // No connection: a thread opened before is on the device; one that never was says so.
            const [held, ops] = await Promise.all([isNetworkError(error) ? loadThread(thread) : Promise.resolve(undefined), pendingMailOps().catch(() => [])]);
            if (mine !== openToken) return;
            if (held) set({ detail: pending.detail(applyMailQueueDetail(held, ops)), detailId: thread, detailFailed: false }, false, 'opened/device');
            else {
              threads.delete(thread);
              useMailOffline.getState().setMissing(isNetworkError(error) ? thread : null);
              set({ detail: null, detailFailed: true }, false, 'openFailed');
            }
          }
        }
      };

      const reloadOpen = async () => {
        const id = get().detailId;
        if (id) await loadDetail(id, true);
      };

      /** Changes a thread's row wherever it shows: the list, the open thread and memory. */
      const changeRow = (thread: string, change: (row: ThreadRow) => ThreadRow, label: string) => {
        views.update((kept) => ({ ...kept, rows: patchRows(kept.rows, thread, change) }));
        threads.update((kept) => patchDetail(kept, thread, change));
        set((s) => ({ rows: patchRows(s.rows, thread, change), detail: s.detail ? patchDetail(s.detail, thread, change) : null }), false, label);
      };

      const rowOf = (thread: string): ThreadRow | undefined => {
        const { rows, detail } = get();
        return rows.find((r) => r.id === thread) ?? (detail?.thread.id === thread ? detail.thread : undefined);
      };

      /** Takes a row out at once and runs the work; a failure puts it back and says `failed`. `toast` runs first, before anything else, so the answer to the press is on screen at once; with one, the rest (the page opening the next thread, the server) waits for that paint (the row and the open thread are hidden in that frame, lib/leaving), so a slow phone still shows the toast and the row gone inside a frame. A failure takes the toast away again. */
      const leave = async (thread: string, work: () => Promise<void>, failed: string, toast?: () => string): Promise<boolean> => {
        const before = get().rows;
        const { index, row } = withoutThread(before, thread);
        const view = get().view;
        const mark = view ? going.begin(thread, view) : 0;
        const toastId = toast?.();
        // The row and the open thread leave the screen in this frame (one attribute each); the rest, the page opening the next thread or going back, the server and the copies in memory, waits for that paint.
        markLeaving([thread]);
        // The list without the row is a render of every row left: with a toast it waits for the toast's paint (the row is hidden already), so that frame carries the toast and nothing else.
        const dropRow = () => {
          if (row) set((s) => ({ rows: withoutThread(s.rows, thread).rows }), false, 'leave/optimistic');
        };
        if (toastId === undefined) dropRow();
        else {
          // The toast fades in: its first frame is clear, so the heavy part waits a few frames' time more.
          await afterPaint(160, 48);
          dropRow();
        }
        threadsLeave([thread], before);
        if (view) views.update((kept) => (sameList(kept.view, view) ? { ...kept, rows: kept.rows.filter((r) => r.id !== thread) } : kept));
        try {
          await work();
          going.end(thread, mark);
        } catch (error) {
          going.cancel(thread, mark);
          if (toastId) useToastStore.getState().removeToast(toastId);
          if (row) set((s) => ({ rows: insertThread(s.rows, row, index) }), false, 'leave/failed');
          toastError(isNetworkError(error) ? MAIL_NEEDS_CONNECTION : responseStatus(error) === 502 ? `${failed} Your mail provider did not do it.` : failed);
          return false;
        }
        return true;
      };

      const after = async () => {
        await Promise.all([refresh(), reloadOpen()]);
      };

      return {
        view: null,
        rows: [],
        updates: null,
        next: '',
        loaded: false,
        failed: false,
        forbidden: false,
        loadingMore: false,
        detail: null,
        detailId: null,
        detailFailed: false,
        drift: '',
        busy: [],

        refresh: () => refresh(),

        show: async (view) => {
          const same = JSON.stringify(get().view) === JSON.stringify(view);
          loadToken += 1;
          const kept = same ? undefined : views.get(viewKey(view));
          let device: Promise<void> = Promise.resolve();
          if (same) set({ view }, false, 'show');
          else if (kept) set({ view, rows: pending.rows(kept.rows), next: kept.next, updates: kept.updates, loaded: true, failed: false, forbidden: false }, false, 'show/kept');
          else set({ view, rows: [], next: '', updates: null, loaded: false, failed: false }, false, 'show');
          // Nothing on screen yet (or the last try failed): the device's copy, while the server is asked.
          if (!kept && (!get().loaded || get().failed)) device = fromDevice(view);
          await refresh(true);
          await device;
        },

        prefetchView: (view) => {
          const key = viewKey(view);
          if (views.has(key) || listsOnTheirWay.has(key)) return;
          const mine = session;
          fetchFirst(view, true).then(
            (answer) => {
              if (mine === session && !views.has(key)) views.set(key, { view, rows: going.rows(answer.threads, view, answer.asked), next: answer.next, updates: answer.updates ?? null });
            },
            () => undefined,
          );
        },

        prefetch: (thread) => {
          if (threads.has(thread) || threadsOnTheirWay.has(thread)) return;
          fetchDetail(thread, true).then(warmNewestBody, () => undefined);
        },

        loadMore: async () => {
          const { view, next, loadingMore } = get();
          if (!view || !next || loadingMore) return;
          const mine = loadToken;
          set({ loadingMore: true }, false, 'more');
          try {
            const answer = await fetchList(view, next);
            if (mine !== loadToken) return;
            set((s) => ({ rows: [...s.rows, ...pending.rows(going.rows(answer.threads, view, answer.asked).filter((t) => !s.rows.some((r) => r.id === t.id)))], next: answer.next, loadingMore: false }), false, 'moreLoaded');
          } catch (error) {
            if (mine !== loadToken) return;
            set({ loadingMore: false }, false, 'moreFailed');
            toastError(isNetworkError(error) ? `Older mail ${MAIL_NEEDS_CONNECTION.toLowerCase()}.` : 'Older mail could not be loaded. Try again in a moment.');
          }
        },

        open: async (thread) => {
          if (thread === null) {
            openToken += 1;
            set({ detailId: null, detail: null, detailFailed: false }, false, 'closed');
            return;
          }
          if (get().detailId === thread && get().detail) return;
          await loadDetail(thread, false);
          // The next one down is the likely next read (J, or Archive and on).
          const rows = get().rows;
          const at = rows.findIndex((r) => r.id === thread);
          const below = at >= 0 ? rows[at + 1] : undefined;
          if (below && get().detailId === thread) get().prefetch(below.id);
        },

        touched: () => {
          void refresh();
        },

        archive: async (thread) => {
          // The toast is up before the server answers; Undo waits for that answer, so the two writes keep their order.
          const done: Promise<boolean> = leave(thread, () => act(thread, { kind: 'archive' }), 'That could not be archived. The mail is still in your Inbox.', () => toastSuccess('Archived', () => void done.then((ok) => (ok ? get().unarchive(thread) : undefined))));
          if (!(await done)) return;
          void refresh();
        },

        unarchive: async (thread) => {
          try {
            await act(thread, { kind: 'unarchive' });
          } catch {
            toastError('That could not be put back.');
            return;
          }
          await after();
        },

        snooze: async (thread, until, words) => {
          if (needsConnection()) return;
          const done: Promise<boolean> = leave(thread, () => threadAction(thread, 'snooze', { until }), 'That could not be snoozed. The mail has not moved.', () => toastSuccess(`Snoozed until ${words}`, () => void done.then((ok) => (ok ? get().unsnooze(thread) : undefined))));
          if (!(await done)) return;
          void refresh();
        },

        unsnooze: async (thread) => {
          if (needsConnection()) return;
          try {
            await threadAction(thread, 'snooze', { until: null });
          } catch (error) {
            toastError(isNetworkError(error) ? MAIL_NEEDS_CONNECTION : 'That could not be woken.');
            return;
          }
          await after();
        },

        move: async (thread, target, options) => {
          const action: MailQueueAction = 'folder' in target ? { kind: 'move', folder: target.folder } : { kind: 'move', to: target.to };
          const row = rowOf(thread);
          const view = get().view;
          // Every move offers Undo, which puts the thread back where it came from (returnTarget); `quiet` (the Undo itself) says nothing.
          const back = returnTarget(row ?? { inbox: true, account: '' }, view, Object.values(useMailAccountsStore.getState().folders).flat());
          const words = 'folder' in target ? `Moved to ${target.name}` : MOVE_WORDS[target.to];
          const done: Promise<boolean> = leave(thread, () => act(thread, action), 'That could not be moved.', options?.quiet ? undefined : () => toastSuccess(words, () => void done.then((ok) => (ok ? get().move(thread, back, { quiet: true }) : undefined))));
          if (!(await done)) return;
          await after();
        },

        moveChip: async (thread, chip, always) => {
          if (needsConnection()) return false;
          const send = () => threadAction(thread, 'chip', always ? { chip, always: true } : { chip });
          const view = get().view;
          // Off the Inbox to Updates, or back: the row leaves the list on screen at once (and the page moves on).
          if (view?.kind === 'box' && view.box === 'inbox' && view.chip !== chip && get().rows.some((r) => r.id === thread)) {
            if (!(await leave(thread, send, 'That could not be moved.'))) return false;
          } else {
            try {
              await send();
            } catch (error) {
              toastError(isNetworkError(error) ? MAIL_NEEDS_CONNECTION : 'That could not be moved.');
              return false;
            }
          }
          await after();
          return true;
        },

        setFlags: async (thread, flags) => {
          const patch: RowPatch = {};
          if (flags.flagged !== undefined) patch.flagged = flags.flagged;
          if (flags.seen !== undefined) patch.unread = !flags.seen;
          const before = rowOf(thread);
          const back: RowPatch = {};
          if (before && patch.flagged !== undefined) back.flagged = before.flagged;
          if (before && patch.unread !== undefined) back.unread = before.unread;
          const mark = pending.begin(thread, patch);
          changeRow(thread, (r) => patchRow(r, patch), 'flags/optimistic');
          let answer: ThreadRow | null;
          try {
            const sent = await sendOrQueue(thread, { kind: 'flags', ...flags });
            answer = sent.queued ? null : sent.row;
          } catch (error) {
            // A later click on the same thread is still on its way: its answer settles the row, not this rollback.
            if (pending.end(thread, mark)) changeRow(thread, (r) => patchRow(r, back), 'flags/failed');
            toastError(responseStatus(error) === 502 ? 'Your mail provider did not take that change.' : 'That could not be changed.');
            return;
          }
          pending.end(thread, mark);
          if (answer) {
            const settled = answer;
            changeRow(thread, (r) => pending.row({ ...r, flagged: settled.flagged, unread: settled.unread }), 'flags/answered');
          }
          // Read or unread also changes the messages' own marks in the open thread.
          if (flags.seen !== undefined && get().detailId === thread) void reloadOpen();
        },

        moveHome: async (thread) => {
          if (needsConnection()) return;
          let undo = '';
          const ok = await leave(
            thread,
            async () => {
              undo = (await moveThreadHome(thread)).undo;
            },
            'That could not be moved to the Home mailbox. Nothing was changed.',
          );
          if (!ok) return;
          toastSuccess('Moved to the Home mailbox', undo ? () => void undoHome(thread, undo) : undefined);
          void refresh();
        },

        block: async (thread, sender) => {
          if (needsConnection()) return;
          const row = rowOf(thread);
          const view = get().view;
          let rule = '';
          const ok = await leave(
            thread,
            async () => {
              rule = (await blockSender(thread, sender.address)).rule.id;
            },
            `${sender.name} could not be blocked. Nothing was changed.`,
          );
          if (!ok) return;
          const back = returnTarget(row ?? { inbox: true, account: '' }, view, Object.values(useMailAccountsStore.getState().folders).flat());
          toastSuccess(`Blocked ${sender.name}. Their mail goes to Spam.`, () => {
            void (async () => {
              try {
                if (rule) await deleteRule(rule);
              } catch {
                toastError(`${sender.name} is still blocked. Delete the rule in Rules to unblock.`);
                return;
              }
              await get().move(thread, back, { quiet: true });
            })();
          });
          await after();
        },

        setMuted: async (thread, muted) => {
          if (needsConnection()) return;
          try {
            await threadAction(thread, 'mute', { muted });
          } catch (error) {
            toastError(isNetworkError(error) ? MAIL_NEEDS_CONNECTION : muted ? 'Muting did not work.' : 'Unmuting did not work.');
            return;
          }
          const before = get().rows;
          await after();
          // Muting puts a thread under Updates: out of the Inbox, and unmuting takes it off Updates. Said, with Undo, only when the row left.
          if (before.some((r) => r.id === thread) && !get().rows.some((r) => r.id === thread)) {
            threadsLeave([thread], before);
            toastSuccess(muted ? 'Muted' : 'Unmuted', () => void get().setMuted(thread, !muted));
          }
        },

        ...findingActions(set, reloadOpen, refresh),

        start: (accounts) => {
          void getDriftUrl().then((url) => set({ drift: url }, false, 'drift'), () => undefined);
          let timer: ReturnType<typeof setTimeout> | null = null;
          const stop = subscribeMail(accounts, (removed) => {
            // A removed message's copy on the device goes with it.
            void dropThreads(removed);
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => void Promise.all([refresh(), reloadOpen()]), 250);
          });
          return () => {
            stop();
            if (timer) clearTimeout(timer);
          };
        },
      };
    },
    { name: 'mail' },
  ),
);

// Memory follows the screen: whatever a view or a thread shows now is what it shows when the person comes back.
useMailStore.subscribe((s, prev) => {
  if (s.view && s.loaded && !s.failed && !s.forbidden && (s.rows !== prev.rows || s.next !== prev.next || s.updates !== prev.updates || s.view !== prev.view)) views.set(viewKey(s.view), { view: s.view, rows: s.rows, next: s.next, updates: s.updates });
  if (s.detail && s.detail !== prev.detail) threads.set(s.detail.thread.id, s.detail);
});

/** Empties mail's memory and the screen's state: another person on this device must never see the last one's mail. */
export function forgetMail(): void {
  views.clear();
  threads.clear();
  pending.clear();
  going.clear();
  listsOnTheirWay.clear();
  threadsOnTheirWay.clear();
  session += 1;
  loadToken += 1;
  openToken += 1;
  useMailStore.setState({ view: null, rows: [], updates: null, next: '', loaded: false, failed: false, forbidden: false, loadingMore: false, detail: null, detailId: null, detailFailed: false, busy: [] });
}

useAuthStore.subscribe((s, prev) => {
  if (s.me?.id === prev.me?.id) return;
  forgetMail();
  // Mail on the device and the writes waiting belong to one person: sync/deviceOwner.ts empties them on sign-out and on a change of person.
});

// Queued writes reaching the server: the lists are read again once, however many went.
let sentTimer: ReturnType<typeof setTimeout> | null = null;
onMailOpSent(() => {
  if (sentTimer) clearTimeout(sentTimer);
  sentTimer = setTimeout(() => void useMailStore.getState().refresh(), 400);
});
