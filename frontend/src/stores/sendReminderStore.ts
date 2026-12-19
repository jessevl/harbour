/**
 * @file sendReminderStore.ts
 * @description The reminder is kept with the draft on the server (`chooseReminder`), and the draft brings it back when it opens (`restoreReminder`). The "Remind me if no reply" chosen in the Send button's menu for the mail being written, until it is sent: either days from the send (1 day, 3 days, 1 week; for a scheduled mail they count from when it goes) or a picked time. The Send button sets and clears it (it clears itself when the compose view goes), and the send path takes it once the server has the mail and asks for the reminder against the sent mail (`POST /api/mail/reminders` with its outbox row). A failure says so and leaves the mail sent.
 * Used by: the Send button and composeStore (after Send).
 */
import { create } from 'zustand';
import { toastError } from '@frameer/components';
import { setReminder } from '@/api/mailApi';
import { setDraftRemind } from '@/api/composeApi';
import type { DraftRemind } from '@/api/composeTypes';
import { laterWords } from '@/lib/compose';
import { nowIn } from '@/lib/calendarDates';
import { remindChoices, type RemindChoice } from '@/lib/reminders';
import { useHouseholdStore } from '@/stores/householdStore';

export type PendingReminder = { kind: 'in'; id: RemindChoice['id']; label: string } | { kind: 'at'; at: string; words: string };

interface SendReminderState {
  pending: PendingReminder | null;
  set: (pending: PendingReminder | null) => void;
}

export const useSendReminder = create<SendReminderState>()((set) => ({ pending: null, set: (pending) => set({ pending }) }));

/** Chooses (or clears) the reminder of the draft being written and keeps it with the draft on the server, so closing the window and opening the draft again from Drafts shows it. */
export function chooseReminder(pending: PendingReminder | null, draft: string | undefined): void {
  useSendReminder.getState().set(pending);
  if (!draft) return;
  const body = pending ? (pending.kind === 'in' ? { kind: 'in' as const, id: pending.id, label: pending.label } : { kind: 'at' as const, at: pending.at, words: pending.words }) : null;
  void setDraftRemind(draft, body).catch(() => undefined);
}

/** A draft that opens shows the reminder it was left with (none for a fresh one). */
export function restoreReminder(remind: DraftRemind | undefined): void {
  const id = remind?.kind === 'in' ? (['1d', '3d', '1w'] as const).find((known) => known === remind.id) : undefined;
  useSendReminder.getState().set(remind?.kind === 'at' ? remind : remind?.kind === 'in' && id ? { kind: 'in', id, label: remind.label } : null);
}

/** The instant a pending reminder looks for a reply, and how to say it. */
export function reminderTime(pending: PendingReminder, tz: string, sendAt?: string, now = new Date()): { at: string; words: string } {
  if (pending.kind === 'at') return { at: pending.at, words: pending.words };
  const choice = remindChoices(now, tz, sendAt).find((c) => c.id === pending.id);
  const at = choice?.at ?? remindChoices(now, tz, sendAt)[0]?.at ?? '';
  return { at, words: laterWords(at, nowIn(tz).date) };
}

/** Called by the send path once the server took the mail: asks for the chosen reminder, if there is one. */
export async function remindAfterSend(outbox: string, sendAt?: string): Promise<void> {
  const pending = useSendReminder.getState().pending;
  if (!pending) return;
  useSendReminder.getState().set(null);
  const tz = useHouseholdStore.getState().household?.timeZone ?? 'Europe/Amsterdam';
  try {
    await setReminder({ outbox }, reminderTime(pending, tz, sendAt).at);
  } catch {
    toastError('The mail went, but the reminder could not be set. Set it from the sent mail.');
  }
}
