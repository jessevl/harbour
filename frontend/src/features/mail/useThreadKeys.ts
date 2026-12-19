/**
 * @file useThreadKeys.ts
 * @description The keys of the open thread: E archives (a thread in the Inbox), M mutes, R replies, A replies to all, F forwards. B (snooze) and the other bar keys belong to the bar's own buttons. The same in a box and beside the hits of a search.
 * Used by: the mail page and the search results.
 */
import type { ThreadRow } from '@/api/mailTypes';
import { useShortcut } from '@/lib/shortcuts';
import { useMailStore } from '@/stores/mailStore';
import { useStartDraft } from './replyStart';

export function useThreadKeys(open: ThreadRow | null): void {
  const startDraft = useStartDraft();
  useShortcut('mail.archive', open?.inbox ? () => void useMailStore.getState().archive(open.id) : null);
  useShortcut('mail.mute', open ? () => void useMailStore.getState().setMuted(open.id, !open.muted) : null);
  useShortcut('mail.reply', open ? () => void startDraft('reply') : null);
  useShortcut('mail.replyAll', open ? () => void startDraft('reply-all') : null);
  useShortcut('mail.forward', open ? () => void startDraft('forward') : null);
}
