/**
 * @file RecentlyDeleted.tsx
 * @description Recently deleted (`/calendar/deleted`, from the calendar pane): the events the person deleted, or that someone deleted from a calendar they may change, in the last 30 days, newest first. Each row has the title, when it was, the calendar, who deleted it (and whether on a phone) and when, Restore, and Delete for good, which asks first. A restored event is back in its calendar at once (the open windows are fetched again) and on phones at their next sync; one with guests says they may have been told it was cancelled, since nobody is invited again by itself. The list needs the server; loading, a list that could not be read (with Try again) and an empty list each say so.
 * Used by: the `/calendar/deleted` route.
 */
import { useCallback, useEffect, useMemo, useState } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { getCollections } from '@/api/calendarApi';
import { forgetDeleted, listDeleted, restoreDeleted, type DeletedEvent } from '@/api/deletedApi';
import { requestErrorMessage } from '@/api/requestError';
import { nowIn } from '@/lib/calendarDates';
import { deletedLine, deletedWhen } from '@/lib/recentlyDeleted';
import { useCalendarStore } from '@/stores/calendarStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { refetchOpenWindows } from '@/sync/dav/windows';
import { QuietEmpty } from '@/ui/QuietEmpty';

const BUTTON = 'inline-flex h-8 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
const RESTORE = 'inline-flex h-8 items-center rounded-full bg-[var(--coral-strong)] px-3 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';

type Load = { state: 'loading' } | { state: 'failed' } | { state: 'ready'; events: DeletedEvent[] };

/** The list and what Restore and Delete for good do to it. */
function useRecentlyDeleted() {
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState<string | null>(null);
  const fetchList = useCallback(() => {
    listDeleted()
      .then((events) => setLoad({ state: 'ready', events }))
      .catch(() => setLoad({ state: 'failed' }));
  }, []);
  useEffect(fetchList, [fetchList]);
  const reload = () => {
    setLoad({ state: 'loading' });
    fetchList();
  };
  const drop = (id: string) => setLoad((l) => (l.state === 'ready' ? { state: 'ready', events: l.events.filter((e) => e.id !== id) } : l));

  const restore = async (event: DeletedEvent) => {
    setBusy(event.id);
    try {
      await restoreDeleted(event.id);
      drop(event.id);
      void refetchOpenWindows();
      const title = event.summary || 'The event';
      toastSuccess(event.guests > 0 ? `${title} is back. If its guests were told it was cancelled, invite them again from the event.` : `${title} is back`);
    } catch (error) {
      toastError(requestErrorMessage(error, `${event.summary || 'The event'} could not be restored`));
    } finally {
      setBusy(null);
    }
  };
  const forget = (event: DeletedEvent) => {
    useConfirmStore.getState().requestConfirm({
      title: `Delete ${event.summary || 'this event'} for good?`,
      message: 'It cannot be restored after this.',
      confirmLabel: 'Delete for good',
      variant: 'danger',
      onConfirm: () => {
        setBusy(event.id);
        forgetDeleted(event.id)
          .then(() => drop(event.id))
          .catch((error: unknown) => toastError(requestErrorMessage(error, 'It could not be deleted')))
          .finally(() => setBusy(null));
      },
    });
  };
  return { load, busy, reload, restore, forget };
}

function Row({ event, calendar, when, line, busy, onRestore, onForget }: { event: DeletedEvent; calendar: string; when: string; line: string; busy: boolean; onRestore: () => void; onForget: () => void }) {
  const title = event.summary || 'Untitled event';
  return (
    <li data-testid="deleted-row" className="flex flex-wrap items-center gap-3 border-b border-[var(--line)] px-4 py-3 last:border-b-0">
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-semibold text-[var(--ink)]">{title}</p>
        <p className="truncate text-[13.5px] text-[var(--ink)]">{[when, calendar].filter(Boolean).join(' · ')}</p>
        <p className="text-[12.5px] text-[var(--ink-2)]">{line}</p>
      </div>
      <button type="button" className={RESTORE} disabled={busy} onClick={onRestore} aria-label={`Restore ${title}`}>
        Restore
      </button>
      <button type="button" className={BUTTON} disabled={busy} onClick={onForget} aria-label={`Delete ${title} for good`}>
        Delete for good
      </button>
    </li>
  );
}

export function RecentlyDeleted() {
  const { load, busy, reload, restore, forget } = useRecentlyDeleted();
  const collections = useCalendarStore((s) => s.collections);
  const household = useHouseholdStore((s) => s.household);
  const me = useMePerson();
  const tz = household?.timeZone ?? 'Europe/Amsterdam';
  const today = nowIn(tz).date;
  const names = useMemo(() => new Map((household?.people ?? []).map((p) => [p.id, p.name])), [household]);
  const calendarName = (id: string) => collections.find((c) => c.id === id)?.name ?? '';
  // Opened straight from a link, before the calendar ran: the calendars' names come from the server.
  const haveCalendars = collections.length > 0;
  useEffect(() => {
    if (!haveCalendars) getCollections().then((next) => useCalendarStore.setState({ collections: next }), () => undefined);
  }, [haveCalendars]);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <StageCrumb label="Recently deleted" />
      <section aria-label="Recently deleted" {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        <div className="mx-auto flex max-w-[680px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
          <h1 className="text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Recently deleted</h1>
          <p className="text-sm text-[var(--ink-2)]">Events deleted in the last 30 days from calendars you can change, in Harbour or on a phone. After 30 days they are gone for good.</p>
          {load.state === 'loading' ? (
            <p role="status" className="text-sm text-[var(--ink-2)]">
              Loading…
            </p>
          ) : load.state === 'failed' ? (
            <div data-testid="deleted-failed" className="flex flex-wrap items-center gap-3 text-sm text-[var(--ink)]">
              <p>Recently deleted could not be loaded. It needs a connection.</p>
              <button type="button" className={BUTTON} onClick={reload}>
                Try again
              </button>
            </div>
          ) : load.events.length === 0 ? (
            <QuietEmpty section="calendar" size="full" title="Nothing was deleted" testId="deleted-empty">
              Events you delete stay here for 30 days, so you can bring them back.
            </QuietEmpty>
          ) : (
            <ul className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
              {load.events.map((event) => (
                <Row
                  key={event.id}
                  event={event}
                  calendar={calendarName(event.collection)}
                  when={deletedWhen(event, tz)}
                  line={deletedLine(event, names, me?.id, today, tz)}
                  busy={busy === event.id}
                  onRestore={() => void restore(event)}
                  onForget={() => forget(event)}
                />
              ))}
            </ul>
          )}
        </div>
      </section>
    </div>
  );
}
