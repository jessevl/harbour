/**
 * @file ShareLinkDialog.tsx
 * @description "Share as a link" for a calendar: the choice of what the link shows (busy times only, or full details; a work calendar only busy times), a button that makes the secret read-only .ics address, the address with a Copy button, and Revoke, which ends it at once. Making a new link replaces the old. The address says how to use it (paste it into another calendar app's "subscribe") and that anyone who has it can read the calendar.
 * Used by: the calendar pane's Calendars section (a calendar's menu).
 */
import { useEffect, useState } from 'react';
import { calendarName } from '@/lib/calendarDefault';
import { AdaptiveDialog, Segmented, toastError, toastSuccess } from '@frameer/components';
import { getCalendarFeed, publishCalendarFeed, revokeCalendarFeed, type CalendarFeed } from '@/api/calendarApi';
import type { CalCollection } from '@/api/davTypes';
import { requestErrorMessage } from '@/stores/authStore';
import { PRIMARY_BUTTON, QUIET_BUTTON } from '@/ui/connect/buttons';

type Level = 'busy' | 'everything';

export function ShareLinkDialog({ collection, onClose }: { collection: CalCollection; onClose: () => void }) {
  const [feed, setFeed] = useState<CalendarFeed | null>(null);
  const [level, setLevel] = useState<Level>('busy');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    getCalendarFeed(collection.id)
      .then((found) => {
        if (!live) return;
        setFeed(found);
        if (found.level) setLevel(found.level);
      })
      .catch(() => live && setFeed({ active: false }));
    return () => {
      live = false;
    };
  }, [collection.id]);

  const run = async (work: () => Promise<void>, failure: string) => {
    setBusy(true);
    try {
      await work();
    } catch (error) {
      toastError(requestErrorMessage(error, failure));
    } finally {
      setBusy(false);
    }
  };
  const make = () => run(async () => setFeed(await publishCalendarFeed(collection.id, level)), 'Could not make the link');
  const revoke = () =>
    run(async () => {
      await revokeCalendarFeed(collection.id);
      setFeed({ active: false });
      toastSuccess('The link no longer works');
    }, 'Could not end the link');
  const copy = () => {
    if (!feed?.url) return;
    navigator.clipboard
      .writeText(feed.url)
      .then(() => toastSuccess('Link copied'))
      .catch(() => toastError('Could not copy. Select the link and copy it.'));
  };
  const options = [
    { id: 'busy' as const, label: 'Busy times only' },
    ...(collection.work ? [] : [{ id: 'everything' as const, label: 'Full details' }]),
  ];

  return (
    <AdaptiveDialog onClose={onClose} title={`Share ${calendarName(collection)} as a link`} size="lg">
      <div className="space-y-4" data-testid="share-link-dialog">
        <p className="text-[13.5px] leading-[1.5] text-[var(--ink-2)]">
          Anyone who has the link can read this calendar in another calendar app, without signing in. It is read-only and you can end it at any time.
        </p>
        <div className="space-y-1.5">
          <span className="text-[13px] font-medium text-[var(--ink-2)]">What the link shows</span>
          <div>
            <Segmented label="What the link shows" options={options} value={level} onChange={setLevel} />
          </div>
          <p className="text-[12.5px] text-[var(--ink-2)]">
            {level === 'busy' ? 'Only that you are busy, and when. No titles, places or notes.' : 'Titles, places and notes. Private events still show as busy, and reminders and guests are never included.'}
            {collection.work ? ' A work calendar only goes out as busy times.' : ''}
          </p>
        </div>
        {feed?.active && feed.url ? (
          <div className="space-y-1.5">
            <label htmlFor="feed-url" className="text-[13px] font-medium text-[var(--ink-2)]">
              The link{feed.level ? ` (${feed.level === 'busy' ? 'busy times only' : 'full details'})` : ''}
            </label>
            <div className="flex gap-2">
              <input id="feed-url" readOnly value={feed.url} onFocus={(event) => event.currentTarget.select()} className="h-9 min-w-0 flex-1 rounded-[var(--radius-glyph)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 font-mono text-[12.5px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" />
              <button type="button" className={PRIMARY_BUTTON} onClick={copy}>Copy</button>
            </div>
            <p className="text-[12.5px] text-[var(--ink-2)]">
              {feed.fetches ? `Fetched ${feed.fetches} time${feed.fetches === 1 ? '' : 's'}. ` : 'Not fetched yet. '}Making a new link ends this one.
            </p>
          </div>
        ) : null}
        <div className="flex justify-end gap-2">
          {feed?.active ? (
            <button type="button" className={QUIET_BUTTON} disabled={busy} onClick={() => void revoke()}>
              Revoke the link
            </button>
          ) : null}
          <button type="button" className={feed?.active ? QUIET_BUTTON : PRIMARY_BUTTON} disabled={busy || feed === null} onClick={() => void make()}>
            {feed?.active ? 'Make a new link' : 'Make the link'}
          </button>
          <button type="button" className={QUIET_BUTTON} onClick={onClose}>Done</button>
        </div>
      </div>
    </AdaptiveDialog>
  );
}
