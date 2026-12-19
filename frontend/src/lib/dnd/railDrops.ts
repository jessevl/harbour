/**
 * @file railDrops.ts
 * @description What the rail's buttons do with a drop. A mail (a thread or an attachment chip) on Calendar opens the calendar at that day with a new all-day event from the mail: its title from the subject, the mail as its source (the newest message's Message-ID for a thread), an attachment's name in the notes, and the person as who it is for when the mail is in their own account. Nothing is made until Save. A contact on Mail starts a new mail to that contact.
 * Used by: the rail (Rail, RailDropMonth).
 */
import type { Recipient } from '@/api/composeTypes';
import { dropEventDraft, mailEventFor } from '@/lib/mailEvent';
import { useAuthStore } from '@/stores/authStore';
import { useNavigationStore } from '@/stores/navigationStore';
import type { DragPayload } from './payload';

/** Whether the calendar takes this payload. */
export const isMailPayload = (payload: DragPayload): boolean => payload.kind === 'thread' || payload.kind === 'attachment';

/** Puts the new-event draft for a dropped mail in the calendar store and opens the panel; false when the mail has no message to point at. */
export async function draftEventFromDrop(payload: DragPayload, day: string): Promise<boolean> {
  if (payload.kind !== 'thread' && payload.kind !== 'attachment') return false;
  let messageId: string;
  if (payload.kind === 'attachment') {
    messageId = payload.messageId;
  } else {
    // The mail API stays out of the entry chunk until a drop needs it.
    const { getThread } = await import('@/api/mailApi');
    const detail = await getThread(payload.thread.id);
    messageId = detail.messages[detail.messages.length - 1]?.messageId ?? '';
  }
  if (!messageId) return false;
  // The calendar store stays out of the mail chunk until this is used.
  const { useCalendarStore } = await import('@/stores/calendarStore');
  const calendar = useCalendarStore.getState();
  calendar.select(null);
  calendar.goTo(day);
  const accountId = payload.kind === 'thread' ? payload.thread.account : payload.account;
  // The accounts store stays out of the entry chunk too (the rail is in it).
  const { useMailAccountsStore } = await import('@/stores/mailAccountsStore');
  const account = useMailAccountsStore.getState().accounts.find((a) => a.id === accountId);
  const forWho = mailEventFor(account, useAuthStore.getState().me?.id);
  calendar.setDraft(dropEventDraft(payload.kind === 'thread' ? payload.thread.subject : payload.subject, day, messageId, payload.kind === 'attachment' ? payload.name : undefined, forWho));
  useNavigationStore.getState().setSidePanelOpen(true);
  return true;
}

/** A new mail to a contact: the draft is made with the recipient already in To, and its id is returned for the compose route. */
export async function draftMailTo(payload: DragPayload): Promise<string | null> {
  if (payload.kind !== 'contact') return null;
  const { createDraft, saveDraft } = await import('@/api/composeApi');
  const draft = await createDraft({ kind: 'new' });
  const to: Recipient = { name: payload.name, address: payload.address, card: '', home: '', members: [] };
  const saved = await saveDraft(draft.id, { account: draft.account, to: [to], cc: draft.cc, bcc: draft.bcc, subject: draft.subject, body: draft.body, version: draft.version });
  return saved.draft.id;
}
