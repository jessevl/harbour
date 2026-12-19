/**
 * @file mailEvent.ts
 * @description The draft of an event made from a mail: the title is the subject without "Re:" and "Fwd:", the mail's Message-ID is its source (so the event says where it came from), and an attachment's name goes into the notes, and a mail that came to the person's own account is for them (the Home mailbox's mail is the household's, so it is for nobody until chosen). Used by "Make an event from this mail…" and by a mail dropped on the rail's Calendar button, which makes an all-day event on the day it lands on. Nothing is created until the person saves the draft.
 * Used by: the thread menu and the rail's drop on Calendar.
 */
import type { MailAccount } from '@/api/mailTypes';
import type { EventDraft } from '@/stores/calendarStore';
import { defaultCalendar } from './calendarDefault';

/** "Re: Fwd: Sports day" is "Sports day" as an event's title. */
export function eventTitle(subject: string): string {
  return subject.replace(/^(\s*(re|fwd?|aw|antw)\s*:\s*)+/i, '').trim() || subject.trim();
}

/** Who an event made from a mail is for at first: the signed-in person when the mail is in their own account, nobody for the Home mailbox (or an account not known here). */
export function mailEventFor(account: Pick<MailAccount, 'home' | 'owner'> | undefined, me: string | undefined): string[] {
  return account && !account.home && me && account.owner === me ? [me] : [];
}

/** The new-event draft for a mail dropped on a day: all day, on the default calendar (calendarDefault.ts), with the mail as its source. */
export function dropEventDraft(subject: string, day: string, messageId: string, attachment?: string, forWho: string[] = []): EventDraft {
  return {
    title: eventTitle(subject),
    day,
    from: null,
    to: null,
    for: forWho,
    location: '',
    rrule: '',
    calendar: defaultCalendar(),
    source: messageId,
    ...(attachment ? { notes: attachment } : {}),
  };
}
