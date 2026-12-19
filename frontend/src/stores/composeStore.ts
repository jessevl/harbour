/**
 * @file composeStore.ts
 * @description Writing a mail: the open draft with its local edits (saved by composeSave: as you type, tried again after a failure, merged with another adult's version of a shared draft), attachments with their upload progress, Send and Send later, Discard with Undo (the draft is deleted only when the toast ends), the Undo toasts (undoToastStore, which the shell shows over every section), and the lists the pane and the status line show (drafts, the outbox). Nothing about a mail's text is kept here after the draft closes, except on the device: text the server has not got yet is kept sealed (composeSave, deviceDrafts) and comes back when the draft opens.
 * Used by: the compose view, the reply buttons, the drafts and scheduled pages, the Undo toast and the status line.
 */
import { withLead } from '@/lib/replyLead';
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { toastError } from '@frameer/components';
import { ClientResponseError } from 'pocketbase';
import { attachFile, createDraft, discardDraft, getDraft, listDrafts, listFrom, listOutbox, removeAttachment, retryOutbox, saveDraft, sendDraft, undoSend, type NewDraft } from '@/api/composeApi';
import { subscribeMail } from '@/api/mailApi';
import type { Draft, FromAddress, OutboxRow, Recipient } from '@/api/composeTypes';
import { responseStatus } from '@/api/calendarApi';
import { sentNames, withRecipients } from '@/lib/compose';
import { invalidRecipients } from '@/lib/recipientText';
import { fieldsOf, type DraftFields } from '@/lib/draftMerge';
import { scalePicture, PictureUnreadable } from '@/lib/pictureScale';
import { loadLocalDraft } from '@/sync/mail/deviceDrafts';
import { rememberPicture } from './draftPictures';
import { createSaver, type DraftConflict, type SaveState } from './composeSave';
import { MAIL_NEEDS_CONNECTION, mailOffline } from './mailOffline';
import { remindAfterSend, restoreReminder } from './sendReminderStore';
import { askLoseUnsaved } from './unsavedDraft';
import { useUndoToastStore } from './undoToastStore';

export const UNDO_MS = 10_000;

type Fields = Pick<Draft, 'account' | 'from' | 'to' | 'cc' | 'bcc' | 'subject'>;

/** A file on its way to the draft. */
export interface Upload {
  key: string;
  name: string;
  size: number;
  sent: number;
}

interface ComposeState {
  draft: Draft | null;
  /** `missing` when the draft is not there (discarded, sent, or not the person's). */
  status: 'idle' | 'loading' | 'ready' | 'missing';
  save: SaveState;
  /** Counts the times the body was replaced from outside the editor (the server's signature swap, another adult's version); the editor opens it again on a change. */
  bodyEpoch: number;
  /** Both this device and someone else changed the same fields of a shared draft. */
  conflict: DraftConflict | null;
  from: FromAddress[];
  uploads: Upload[];
  sending: boolean;
  sendError: string;
  drafts: Draft[];
  draftsLoaded: boolean;
  /** The last reading of the drafts and the outbox failed (Drafts and Scheduled say so, with Try again, rather than look empty). */
  listsFailed: boolean;
  outbox: OutboxRow[];

  open: (id: string) => Promise<void>;
  /** Saves what is waiting and lets go of the draft. */
  close: () => Promise<void>;
  /** Saves what waits now; true when the server has everything. */
  saveNow: () => Promise<boolean>;
  edit: (patch: Partial<Fields>) => void;
  setBody: (text: string, html: string) => void;
  /** Attaches the files one after the other, with their progress in `uploads`. */
  attach: (files: readonly File[]) => Promise<void>;
  unattach: (attachment: string) => Promise<void>;
  /** Adds a picture to the text: scaled down, uploaded as an inline picture of the draft. Null (with a toast saying why) when it could not be added. */
  addPicture: (file: File) => Promise<{ cid: string; alt: string } | null>;
  /** Sends (or schedules, with `later`); true when the server took it. */
  send: (later?: { at: string; words: string }) => Promise<boolean>;
  /** Puts the draft away with an Undo toast and deletes it when the toast ends; `quiet` deletes at once without one (an empty new mail). */
  discard: (options?: { quiet?: boolean }) => Promise<boolean>;
  /** The person chose to lose what could not be saved: this device's copy of it goes too. */
  forgetUnsaved: () => Promise<void>;
  /** Shows this device's version of a conflict, or the other again. */
  swapConflict: () => void;
  dismissConflict: () => void;
  /** Starts a draft on the server and returns its id, or null when the server refused. `to` fills To at once (a mail written from Contacts); `lead` puts a quick reply first in the body. */
  start: (input: NewDraft, to?: readonly Recipient[], lead?: string) => Promise<string | null>;
  /** Adds people to To of `draft` once it is the open draft (a mail started from Contacts while the compose window is open). */
  addRecipients: (draft: string, to: readonly Recipient[]) => Promise<void>;
  /** Puts a quick reply at the top of a reply draft already in progress once it is open here, and opens the editor on it again. Resolves false when the draft did not open in time. */
  addLead: (draft: string, lead: string) => Promise<boolean>;
  /** Undo of a send from the toast: the draft that opens again, or null when it was too late. */
  undo: () => Promise<string | null>;
  /** Undo of a discard from the toast: the draft to open again, or null when it is gone. */
  undoDiscard: () => string | null;
  loadLists: () => Promise<void>;
  retry: (outbox: string) => Promise<void>;
  /** Cancels a scheduled mail (Undo until it sends); its draft is kept. */
  cancelScheduled: (outbox: string) => Promise<void>;
  /** Follows the accounts' topics so Drafts, Scheduled and the status line stay current. */
  follow: (accounts: readonly string[]) => () => void;
}

/** A draft just made by `start`, with the sender addresses asked for beside it, for the `open` that follows within moments: opening it then needs no second round trip (a phone's mail opens one request sooner). Used once, and only while fresh. */
const FRESH_MS = 5000;
const fresh = new Map<string, { draft: Draft; from: Promise<FromAddress[]>; at: number }>();

let toastTimer: ReturnType<typeof setTimeout> | null = null;
let openToken = 0;
let uploadKey = 0;
/** Drafts put away by Discard, deleted when their toast ends; what was on screen is kept for Undo. */
const discarding = new Map<string, { draft: Draft; timer: ReturnType<typeof setTimeout> }>();
/** Discards still inside their Undo window, kept in this browser too: a page that goes away mid-window (a reload, a closed tab, a request the browser dropped while unloading) cannot lose the discard, because the next page load finishes it (`finishLeftDiscards`). */
const LEFT_KEY = 'harbour-mail-discarding';
function leftDiscards(): string[] {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(LEFT_KEY) ?? '[]');
    return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}
function keepLeftDiscards(ids: string[]): void {
  try {
    if (ids.length === 0) localStorage.removeItem(LEFT_KEY);
    else localStorage.setItem(LEFT_KEY, JSON.stringify(ids));
  } catch {
    // Storage refused: the pagehide request and the timer still discard.
  }
}
const noteDiscard = (id: string) => keepLeftDiscards([...leftDiscards().filter((x) => x !== id), id]);
const forgetDiscard = (id: string) => keepLeftDiscards(leftDiscards().filter((x) => x !== id));
/** Once per page load: the discards an earlier page left unfinished are made now (not shown in the lists, no toast: there is nothing left to undo). */
let leftFinished = false;
async function finishLeftDiscards(): Promise<void> {
  if (leftFinished) return;
  leftFinished = true;
  for (const id of leftDiscards()) {
    if (discarding.has(id)) continue;
    try {
      await discardDraft(id);
    } catch (error) {
      // Gone already (404) or not this person's (403): either way there is nothing to keep.
      if (!(error instanceof ClientResponseError) || ![403, 404].includes(error.status)) continue;
    }
    forgetDiscard(id);
  }
}
/** The fields to put back when a discarded draft opens again (its last words may not have been saved). */
let restore: { id: string; fields: DraftFields } | null = null;

function serverWords(error: unknown): string {
  return error instanceof ClientResponseError && typeof error.response.message === 'string' ? error.response.message : '';
}

const START_FAILED: Record<NewDraft['kind'], string> = {
  new: 'A new mail could not be started. Try again.',
  reply: 'The reply could not be started. Try again.',
  'reply-all': 'The reply could not be started. Try again.',
  forward: 'The forward could not be started. Try again.',
};

/** What a refused start says, in Harbour's words for the case at hand. */
export function startFailedText(kind: NewDraft['kind'], status: number | null): string {
  if (status === 503) return 'That account needs its password again before it can send.';
  if (status === 403) return 'You may not write from that account.';
  if (status === 502 && kind !== 'new') return `The original mail could not be read from your provider, so ${kind === 'forward' ? 'the forward' : 'the reply'} could not be started. Try again.`;
  if (status === 0) return `${MAIL_NEEDS_CONNECTION} to start a mail.`;
  return START_FAILED[kind];
}

/** What a refused send says. A 400 carries the server's own sentence about the field (no recipient, a time in the past). */
function sendFailedText(error: unknown): string {
  const status = responseStatus(error);
  if (status === 400 && serverWords(error)) return serverWords(error);
  if (status === 409) return 'This draft changed on another device just now. Look it over and send it again.';
  if (status === 503) return 'Sign in to this account again to send from it (Settings › Mail accounts).';
  if (status === 403) return 'You may not send from that account. Choose another in From.';
  if (status === 0) return `${MAIL_NEEDS_CONNECTION}. Your draft is kept; send it when you are back online.`;
  return 'This was not sent. Nothing left your account; try again.';
}

function attachFailedText(file: File, error: unknown): string {
  const status = responseStatus(error);
  if (status === 413) return `“${file.name}” was not attached: attachments can be 25 MB in all.`;
  if (status === 0 || mailOffline()) return `“${file.name}” was not attached. ${MAIL_NEEDS_CONNECTION}.`;
  return `“${file.name}” could not be attached. Try again.`;
}

function pictureFailedText(file: File, error: unknown): string {
  const status = responseStatus(error);
  if (status === 413) return `“${file.name}” is too big to add: a message can carry 25 MB in all, pictures and attachments together.`;
  if (status === 0 || mailOffline()) return `“${file.name}” was not added. ${MAIL_NEEDS_CONNECTION}.`;
  return `“${file.name}” could not be added as a picture. Try again.`;
}

export const useComposeStore = create<ComposeState>()(
  devtools(
    (set, get) => {
      const saver = createSaver(get, (patch, action) => set(patch, false, action));

      const showToast = (toast: { kind: 'sent' | 'discarded'; outbox: string; draft: string; text: string }) => {
        if (toastTimer) clearTimeout(toastTimer);
        const id = useUndoToastStore.getState().show({ ...toast, until: Date.now() + UNDO_MS });
        toastTimer = setTimeout(() => {
          useUndoToastStore.getState().clear(id);
          void get().loadLists();
        }, UNDO_MS);
      };

      /** The discard that waited for its toast: now at the server and the provider. */
      const discardNow = async (id: string) => {
        discarding.delete(id);
        try {
          await discardDraft(id);
          forgetDiscard(id);
        } catch {
          forgetDiscard(id);
          toastError('The draft could not be discarded, so it is still under Drafts.');
        }
        await get().loadLists();
      };

      const letGo = (patch: Partial<ComposeState>, action: string) => {
        openToken += 1;
        saver.stop();
        set({ draft: null, status: 'idle', conflict: null, uploads: [], ...patch }, false, action);
      };

      return {
        draft: null,
        status: 'idle',
        save: 'saved',
        bodyEpoch: 0,
        conflict: null,
        from: [],
        uploads: [],
        sending: false,
        sendError: '',
        drafts: [],
        draftsLoaded: false,
        listsFailed: false,
        outbox: [],

        open: async (id) => {
          const mine = ++openToken;
          // Another draft still open (the window gives way to an inline reply, or the page to the window): its edits are saved first.
          if (get().draft && get().draft?.id !== id) await saver.flush();
          if (mine !== openToken) return;
          saver.stop();
          set({ draft: null, status: 'loading', save: 'saved', sendError: '', sending: false, conflict: null, uploads: [] }, false, 'opening');
          try {
            const kept = fresh.get(id);
            fresh.delete(id);
            const known = kept && Date.now() - kept.at < FRESH_MS ? kept : null;
            const [draft, from, local] = await Promise.all([known ? known.draft : getDraft(id), known ? known.from : listFrom(), loadLocalDraft(id)]);
            if (mine !== openToken) return;
            saver.opened(draft);
            set({ draft, from, status: 'ready' }, false, 'opened');
            restoreReminder(draft.remind);
            saver.restore(draft, local);
            if (restore?.id === id) {
              const fields = restore.fields;
              restore = null;
              if (JSON.stringify(fields) !== JSON.stringify(fieldsOf(draft))) saver.edit(fields);
            }
          } catch (error) {
            if (mine === openToken) set({ status: 'missing' }, false, 'missing');
            // A draft the server says is not there takes its kept text with it.
            if (responseStatus(error) === 404) void saver.forget(id);
          }
        },

        close: async () => {
          const mine = ++openToken;
          await saver.flush();
          // Something opened a draft while this one was saving: it keeps the store.
          if (mine !== openToken) return;
          // A draft nobody edited (a reply opened and left, a new mail left blank) is not kept: not here, not at the provider.
          const left = get().draft;
          const unused = !!left?.untouched && get().save === 'saved';
          saver.stop();
          set({ draft: null, status: 'idle', sendError: '', conflict: null, uploads: [] }, false, 'closed');
          if (left && unused) void saver.forget(left.id).then(() => discardNow(left.id));
          else void get().loadLists();
        },

        saveNow: async () => {
          await saver.flush();
          return get().save === 'saved';
        },

        edit: (patch) => saver.edit(patch),

        setBody: (text, html) => saver.edit({ body: { text, html } }),

        attach: async (files) => {
          for (const file of files) {
            const d = get().draft;
            if (!d) return;
            uploadKey += 1;
            const key = `u${uploadKey}`;
            set({ uploads: [...get().uploads, { key, name: file.name, size: file.size, sent: 0 }] }, false, 'uploading');
            const progress = (sent: number) => set({ uploads: get().uploads.map((u) => (u.key === key ? { ...u, sent } : u)) }, false, 'progress');
            try {
              const attachment = await saver.mutate(async () => {
                const up = await attachFile(d.id, file, progress);
                return { version: up.version, value: up.attachment };
              });
              const now = get().draft;
              if (now && now.id === d.id && !now.attachments.some((a) => a.id === attachment.id)) set({ draft: { ...now, untouched: false, attachments: [...now.attachments, attachment] } }, false, 'attached');
            } catch (error) {
              toastError(attachFailedText(file, error));
            } finally {
              set({ uploads: get().uploads.filter((u) => u.key !== key) }, false, 'uploaded');
            }
          }
        },

        addPicture: async (file) => {
          const d = get().draft;
          if (!d) return null;
          uploadKey += 1;
          const key = `u${uploadKey}`;
          set({ uploads: [...get().uploads, { key, name: file.name, size: file.size, sent: 0 }] }, false, 'uploading');
          try {
            const scaled = await scalePicture(file);
            const attachment = await saver.mutate(async () => {
              const up = await attachFile(d.id, scaled, (sent) => set({ uploads: get().uploads.map((u) => (u.key === key ? { ...u, size: scaled.size, sent } : u)) }, false, 'progress'), true);
              return { version: up.version, value: up.attachment };
            });
            rememberPicture(d.id, attachment.id, scaled);
            const now = get().draft;
            if (now && now.id === d.id && !now.attachments.some((a) => a.id === attachment.id)) set({ draft: { ...now, untouched: false, attachments: [...now.attachments, attachment] } }, false, 'pictured');
            return { cid: attachment.id, alt: file.name.replace(/\.[^.]*$/, '') || 'picture' };
          } catch (error) {
            toastError(error instanceof PictureUnreadable ? `“${file.name}” could not be read as a picture.` : pictureFailedText(file, error));
            return null;
          } finally {
            set({ uploads: get().uploads.filter((u) => u.key !== key) }, false, 'uploaded');
          }
        },

        unattach: async (attachment) => {
          const d = get().draft;
          if (!d) return;
          try {
            await saver.mutate(async () => ({ version: await removeAttachment(d.id, attachment), value: null }));
            const now = get().draft;
            if (now && now.id === d.id) set({ draft: { ...now, untouched: false, attachments: now.attachments.filter((a) => a.id !== attachment) } }, false, 'detached');
          } catch {
            toastError(mailOffline() ? `${MAIL_NEEDS_CONNECTION} to remove the attachment.` : 'The attachment could not be removed. Try again.');
          }
        },

        send: async (later) => {
          const held = get().draft;
          if (get().sending || !held) return false;
          const bad = invalidRecipients(held);
          if (bad.length > 0) {
            const list = bad.map((b) => `“${b}”`).join(', ');
            set({ sendError: `${list} ${bad.length === 1 ? 'is not an e-mail address' : 'are not e-mail addresses'}. Correct ${bad.length === 1 ? 'it' : 'them'} or take ${bad.length === 1 ? 'it' : 'them'} off before sending.` }, false, 'sendInvalid');
            return false;
          }
          if (mailOffline()) {
            set({ sendError: `${MAIL_NEEDS_CONNECTION}. Your draft is kept; send it when you are back online.` }, false, 'sendOffline');
            return false;
          }
          set({ sending: true, sendError: '' }, false, 'sending');
          try {
            await saver.flush();
            const d = get().draft;
            if (!d) {
              set({ sending: false }, false, 'sendGone');
              return false;
            }
            if (get().save === 'failed') {
              set({ sendError: 'This could not be saved first, so it was not sent. It is tried again by itself; send once it says Saved.', sending: false }, false, 'sendRefused');
              return false;
            }
            const result = await sendDraft(d.id, d.version, later?.at);
            const names = sentNames(d.to);
            void remindAfterSend(result.outbox, later?.at);
            showToast({ kind: 'sent', outbox: result.outbox, draft: d.id, text: later ? `Scheduled for ${later.words}` : names ? `Sent to ${names}` : 'Sent' });
            letGo({ sending: false }, 'sent');
            void get().loadLists();
            return true;
          } catch (error) {
            set({ sending: false, sendError: sendFailedText(error) }, false, 'sendFailed');
            return false;
          }
        },

        discard: async (options) => {
          const d = get().draft;
          if (!d) return false;
          if (options?.quiet) {
            letGo({}, 'discarded');
            void saver.forget(d.id);
            await discardNow(d.id);
            return true;
          }
          letGo({ drafts: get().drafts.filter((x) => x.id !== d.id) }, 'discarded');
          void saver.forget(d.id);
          noteDiscard(d.id);
          discarding.set(d.id, { draft: d, timer: setTimeout(() => void discardNow(d.id), UNDO_MS) });
          showToast({ kind: 'discarded', outbox: '', draft: d.id, text: 'Draft discarded' });
          return true;
        },

        forgetUnsaved: async () => {
          const d = get().draft;
          if (d) await saver.forget(d.id);
        },

        swapConflict: () => saver.swapConflict(),
        dismissConflict: () => set({ conflict: null }, false, 'conflictSeen'),

        start: async (input, to = [], lead = '') => {
          // Another draft is open and its last text could not be saved: starting this one lets that text go, so ask first.
          if (get().draft && !(await get().saveNow()) && !(await askLoseUnsaved({ title: 'Start another mail without saving?', consequence: 'starting another mail loses it.', confirmLabel: 'Start and lose it' }))) return null;
          if (get().draft && get().save !== 'saved') await get().forgetUnsaved();
          let draft: Draft;
          // The sender addresses are asked for while the draft is made (a failure here is asked again when the draft opens).
          const from = Promise.resolve(listFrom());
          from.catch(() => undefined);
          try {
            draft = await createDraft(input);
          } catch (error) {
            toastError(startFailedText(input.kind, mailOffline() ? 0 : responseStatus(error)));
            return null;
          }
          if (to.length === 0 && lead.trim() === '') {
            fresh.set(draft.id, { draft, from, at: Date.now() });
            return draft.id;
          }
          try {
            const { account, cc, bcc, subject, version } = draft;
            const body = withLead(draft.body, lead);
            return (await saveDraft(draft.id, { account, from: draft.from, to: to.length > 0 ? withRecipients(draft.to, to) : draft.to, cc, bcc, subject, body, version })).draft.id;
          } catch {
            // The mail is started; the person can still add who it goes to, or type the reply they chose.
            toastError(to.length > 0 ? 'The mail is started, but who it goes to could not be filled in.' : 'The reply is started, but the chosen reply could not be put in. Type it in.');
            return draft.id;
          }
        },

        addRecipients: async (id, to) => {
          await draftOpened(id);
          const draft = get().draft;
          if (draft?.id === id) get().edit({ to: withRecipients(draft.to, to) });
        },

        addLead: async (id, lead) => {
          await draftOpened(id);
          const draft = get().draft;
          if (draft?.id !== id) return false;
          const body = withLead(draft.body, lead);
          get().setBody(body.text, body.html);
          set({ bodyEpoch: get().bodyEpoch + 1 }, false, 'leadAdded');
          return true;
        },

        undo: async () => {
          const t = useUndoToastStore.getState().toast;
          if (!t || t.kind !== 'sent') return null;
          if (toastTimer) clearTimeout(toastTimer);
          useUndoToastStore.getState().clear(t.id);
          try {
            const draft = await undoSend(t.outbox);
            void get().loadLists();
            return draft;
          } catch (error) {
            toastError(responseStatus(error) === 409 ? 'It has already gone, so it can’t be taken back.' : 'That could not be undone.');
            return null;
          }
        },

        undoDiscard: () => {
          const t = useUndoToastStore.getState().toast;
          if (!t || t.kind !== 'discarded') return null;
          if (toastTimer) clearTimeout(toastTimer);
          useUndoToastStore.getState().clear(t.id);
          const held = discarding.get(t.draft);
          if (!held) {
            toastError('That draft is discarded already.');
            return null;
          }
          clearTimeout(held.timer);
          discarding.delete(t.draft);
          forgetDiscard(t.draft);
          restore = { id: t.draft, fields: fieldsOf(held.draft) };
          void get().loadLists();
          return t.draft;
        },

        loadLists: async () => {
          try {
            await finishLeftDiscards();
            const [drafts, outbox] = await Promise.all([listDrafts(), listOutbox()]);
            set({ drafts: drafts.filter((d) => !discarding.has(d.id) && !leftDiscards().includes(d.id)), outbox, draftsLoaded: true, listsFailed: false }, false, 'lists');
          } catch {
            set({ draftsLoaded: true, listsFailed: true }, false, 'listsFailed');
          }
        },

        retry: async (outbox) => {
          try {
            await retryOutbox(outbox);
          } catch {
            toastError('That could not be tried again.');
          }
          await get().loadLists();
        },

        cancelScheduled: async (outbox) => {
          try {
            await undoSend(outbox);
          } catch {
            toastError('That could not be taken back; it may have gone already.');
          }
          await get().loadLists();
        },

        follow: (accounts) => {
          void get().loadLists();
          let timer: ReturnType<typeof setTimeout> | null = null;
          const stop = subscribeMail(accounts, () => {
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => void get().loadLists(), 250);
          });
          return () => {
            stop();
            if (timer) clearTimeout(timer);
          };
        },
      };
    },
    { name: 'compose' },
  ),
);

// A page closing during a discard's Undo still discards: the request is sent with keepalive so it outlives the page.
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    for (const [id, held] of discarding) {
      clearTimeout(held.timer);
      void discardDraft(id, true).catch(() => undefined);
    }
    discarding.clear();
  });
}

/** Waits, briefly, until the store has draft `id` open and ready: the window or the inline reply opens it again when it comes forward (an inline reply may have had the store). */
async function draftOpened(id: string): Promise<void> {
  const ready = () => {
    const s = useComposeStore.getState();
    return s.draft?.id === id && s.status === 'ready';
  };
  if (ready()) return;
  await new Promise<void>((resolve) => {
    const stop = useComposeStore.subscribe(() => {
      if (ready()) done();
    });
    const timer = setTimeout(() => done(), 5000);
    function done() {
      clearTimeout(timer);
      stop();
      resolve();
    }
  });
}
