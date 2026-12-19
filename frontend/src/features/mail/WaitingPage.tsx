/**
 * @file WaitingPage.tsx
 * @description Waiting for reply (`/mail/waiting`, the seed's pane row under Scheduled): the threads with a "Remind me if no reply" set, soonest first, each with who it was to, its subject, when Harbour looks for a reply ("Looks Monday 07:30") and Cancel; a row opens its thread. When the time comes without a reply the thread leaves this page and leads the Inbox under "No reply yet". Loading, a list that could not be read (with Try again) and nothing waiting each say so.
 * Used by: the `/mail/waiting` route.
 */
import { useEffect } from 'react';
import { AppLink } from '@frameer/shell/AppLink';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import type { Reminder } from '@/api/mailTypes';
import { nowIn } from '@/lib/calendarDates';
import { laterWords } from '@/lib/compose';
import { subjectOf, threadPath } from '@/lib/mailSelect';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailReminders } from '@/stores/mailRemindersStore';
import { QuietEmpty } from '@/ui/QuietEmpty';
import { MailStatusLine } from './MailStatusLine';
import { TryAgain } from './TryAgain';

const BUTTON = 'inline-flex h-8 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-sm:h-11';

function Row({ reminder, today }: { reminder: Reminder; today: string }) {
  const { thread } = reminder;
  return (
    <li data-testid="waiting-row" className="flex flex-wrap items-center gap-3 border-b border-[var(--line)] px-4 py-3 last:border-b-0">
      <AppLink href={threadPath({ kind: 'box', box: 'sent' }, thread.id)} className="min-w-0 flex-1 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <p className="truncate text-sm font-semibold text-[var(--ink)]">{thread.who || 'No one'}</p>
        <p className="truncate text-[13.5px] text-[var(--ink)]">{subjectOf(thread.subject)}</p>
        <p className="text-[12.5px] text-[var(--ink-2)]">Looks for a reply {laterWords(reminder.due, today)}</p>
      </AppLink>
      <button type="button" aria-label={`Cancel the reminder for ${subjectOf(thread.subject)}`} className={BUTTON} onClick={() => void useMailReminders.getState().cancel(thread.id)}>
        Cancel
      </button>
    </li>
  );
}

export function WaitingPage() {
  const reminders = useMailReminders((s) => s.reminders);
  const loaded = useMailReminders((s) => s.loaded);
  const failed = useMailReminders((s) => s.failed);
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  useEffect(() => {
    void useMailReminders.getState().load();
  }, []);
  const today = nowIn(tz).date;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <StageCrumb label="Waiting for reply" />
      <section aria-label="Waiting for reply" {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        <div className="mx-auto flex max-w-[680px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
          <h1 className="text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Waiting for reply</h1>
          {!loaded ? (
            <p role="status" className="text-sm text-[var(--ink-2)]">
              Loading…
            </p>
          ) : failed && reminders.length === 0 ? (
            <TryAgain testId="waiting-failed" onRetry={() => void useMailReminders.getState().load()}>
              Your reminders could not be loaded.
            </TryAgain>
          ) : reminders.length === 0 ? (
            <QuietEmpty section="mail" size="full" title="Nothing is waiting for a reply" testId="waiting-empty">
              Choose Remind me if no reply in the Send button&apos;s menu, or on a sent mail, and the thread comes back to the top of the Inbox if nobody has written by then.
            </QuietEmpty>
          ) : (
            <ul className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
              {reminders.map((reminder) => (
                <Row key={reminder.id} reminder={reminder} today={today} />
              ))}
            </ul>
          )}
        </div>
      </section>
      <MailStatusLine />
    </div>
  );
}
