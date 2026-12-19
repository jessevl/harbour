/**
 * @file ThreadEvents.tsx
 * @description The lines under a thread's header, one per event made from its mails that the person sees: the calendar icon and "In the calendar: Swimming lesson, Tue 10 Nov 15:00", a link that opens the calendar at that day with the event selected and its panel open. Nothing when no event was made; rows never show these.
 * Used by: ThreadHeader.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import type { MailEvent } from '@/api/mailTypes';
import { eventHref } from '@/lib/calendarSearch';
import { eventLine } from '@/lib/mailFindings';

export function ThreadEvents({ events }: { events: readonly MailEvent[] }) {
  if (events.length === 0) return null;
  return (
    <ul aria-label="In the calendar" className="flex flex-col gap-1" data-testid="thread-events">
      {events.map((event) => (
        <li key={event.object} className="flex min-w-0 items-center gap-1.5 text-[13px] text-[var(--ink-2)]">
          <LineIcon name="calendar" size={15} inherit />
          <AppLink
            href={eventHref(event)}
            className="min-w-0 truncate text-[var(--ink)] underline decoration-[var(--line-2)] underline-offset-2 outline-none hover:decoration-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
            data-testid="thread-event"
          >
            {eventLine(event)}
          </AppLink>
        </li>
      ))}
    </ul>
  );
}
