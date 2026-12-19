/**
 * @file replyStart.ts
 * @description How a reply, a reply to all or a forward begins: the server makes the draft (recipients, `Re:`, the quoted original) from the message the person answers, and compose opens it. The message is the open thread's newest one from someone else (`replyTarget`). On a desktop with the thread open the draft opens inline at the foot of the thread (InlineCompose); on a phone, or with no thread open, it opens on the compose page, which remembers the thread's address so that sending or discarding the reply goes back to it (`returnPath`). A row's menu goes to its thread first and answers once the thread is open there (`replyFromRow`), so the reply shows where the person is. A second Reply on a thread resumes its reply draft in progress (lib/draftWords `replyDraftOf`) instead of making another; a quick reply chip then goes at the top of that draft (`addLead`). Reply, Forward, the inline reply field, the keys R, A and F, the row menu and a sign-up finding's Reply all come through here.
 * Used by: the mail bar, the conversation, the reader, the finding card, the row menu, the compose page and the mail page.
 */
import { useCallback } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { toastError } from '@frameer/components';
import { useIsMobile } from '@frameer/shell/useShellMode';
import type { DraftKind } from '@/api/composeTypes';
import type { MessageRow } from '@/api/mailTypes';
import { holdKeys, releaseKeys } from '@/lib/keyHold';
import { replyTarget } from '@/lib/compose';
import { replyDraftOf } from '@/lib/draftWords';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { useMailStore } from '@/stores/mailStore';

type Navigate = ReturnType<typeof useNavigate>;

/** The thread's address each reply on the compose page came from, by draft: Send and Discard go back there. Kept for the page's life only; a reload falls back to the thread under the Inbox. */
const cameFrom = new Map<string, string>();

/** Where the compose page goes after the draft is sent or discarded: the thread a reply answers, else the Inbox. */
export function returnPath(draft: { id: string; kind: DraftKind; thread: string }): string {
  const known = cameFrom.get(draft.id);
  if (known) return known;
  return draft.kind !== 'new' && draft.thread ? `/mail/inbox/${draft.thread}` : '/mail/inbox';
}

/** Resolves true once the store has `thread` open, false when it cannot be opened or it takes longer than `ms`. */
export function threadOpened(thread: string, ms = 15_000): Promise<boolean> {
  const state = () => {
    const s = useMailStore.getState();
    if (s.detailId !== thread) return null;
    if (s.detail?.thread.id === thread) return true;
    return s.detailFailed ? false : null;
  };
  const now = state();
  if (now !== null) return Promise.resolve(now);
  return new Promise((resolve) => {
    const done = (value: boolean) => {
      clearTimeout(timer);
      stop();
      resolve(value);
    };
    const timer = setTimeout(() => done(false), ms);
    const stop = useMailStore.subscribe(() => {
      const value = state();
      if (value !== null) done(value);
    });
  });
}

/** The id of the reply draft already started for the thread, once the drafts are known. */
async function replyInProgress(thread: string): Promise<string | null> {
  const compose = useComposeStore.getState();
  if (!compose.draftsLoaded) await compose.loadLists();
  return replyDraftOf(useComposeStore.getState().drafts, thread)?.id ?? null;
}

/** Starts a draft of `kind` on the message (the newest from someone else when none is given) and opens it: inline at the foot of the open thread on a desktop, else on the compose page. Resolves false when there was nothing to answer or the server refused (it says so itself). The hook below binds the router and the screen's width; a caller that has no hook of its own (a row's menu, which must not carry them in every row) passes them. */
export async function startDraft(navigate: Navigate, isMobile: boolean, kind: Exclude<DraftKind, 'new'>, message?: MessageRow | null, lead?: string): Promise<boolean> {
  const target = message ?? replyTarget(useMailStore.getState().detail?.messages ?? []);
  if (!target) return false;
  holdKeys();
  const thread = useMailStore.getState().detail?.thread.id;
  // One reply draft per thread: Reply again picks the one in progress up (a forward is always its own).
  const resumed = kind === 'forward' || !thread ? null : await replyInProgress(thread);
  const input = kind === 'forward' ? { kind, forward: target.id } : { kind, replyTo: target.id };
  const id = resumed ?? (await (lead ? useComposeStore.getState().start(input, [], lead) : useComposeStore.getState().start(input)));
  if (!id) {
    releaseKeys();
    return false;
  }
  if (!isMobile && thread) useComposeWindowStore.getState().openInline({ thread, draft: id });
  else {
    if (thread) cameFrom.set(id, window.location.pathname);
    await navigate({ to: '/mail/compose/$draftId', params: { draftId: id } });
  }
  // A quick reply tapped on a thread whose reply is already in progress goes at the top of that draft, not lost.
  if (resumed && lead && lead.trim() !== '' && !(await useComposeStore.getState().addLead(resumed, lead))) {
    toastError('Your reply in progress is open, but the chosen reply could not be put in. Type it in.');
  }
  return true;
}

/** Reply, Reply all or Forward from a row's menu: goes to the thread (`href`) and answers it once it is open there. */
export async function replyFromRow(navigate: Navigate, isMobile: boolean, thread: string, href: string, kind: Exclude<DraftKind, 'new'>): Promise<boolean> {
  if (window.location.pathname !== href) await navigate({ to: href });
  if (!(await threadOpened(thread))) return false;
  return startDraft(navigate, isMobile, kind);
}

/** `startDraft` with the router and the screen's width bound. */
export function useStartDraft(): (kind: Exclude<DraftKind, 'new'>, message?: MessageRow | null, lead?: string) => Promise<boolean> {
  const navigate = useNavigate();
  const isMobile = useIsMobile();
  return useCallback((kind, message, lead) => startDraft(navigate, isMobile, kind, message, lead), [navigate, isMobile]);
}
