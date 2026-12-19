/**
 * @file CalendarsSettings.tsx
 * @description Settings › Calendars: every calendar you have in one group: your own in Harbour (it opens to where your phone reaches it and who sees it), each work feed (shown as busy time, only you read it) and each calendar followed from a link (for you or for the family), with its state on the right; a row opens its fields in place (FeedCard, CalendarFeedParts). Under it, the three ways to add one: from a link (SubscribeDialog), a work calendar (opens in place) and a calendar file once (ImportCalendarDialog). Kids and helpers have no feeds: the server says 403 and the page shows only their own calendar. Replaces Personal in Harbour, Work ICS feed and Calendars from links, whose addresses lead here.
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { calendarFeedsOf, stateOf, workFeedsOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useMePerson } from '@/stores/mePerson';
import { ImportCalendarDialog } from '@/ui/ImportCalendarDialog';
import { SubscribeDialog } from '@/ui/SubscribeDialog';
import { Group, Note, Row } from '@frameer/settings';
import { AddFeed, Others, Rename, WorkFeed } from './CalendarFeedParts';
import { FeedCard } from './FeedCard';

export function CalendarsSettings() {
  const me = useMePerson();
  const { connectors, loaded, forbidden, failed } = useConnectorsStore();
  const [dialog, setDialog] = useState<'link' | 'file' | null>(null);
  const [addingWork, setAddingWork] = useState(false);
  const [opened, setOpened] = useState('');
  useEffect(() => useConnectorsStore.getState().start(), []);
  const work = forbidden ? [] : workFeedsOf(connectors, me?.id ?? '');
  const feeds = forbidden ? [] : calendarFeedsOf(connectors, me?.id ?? '');
  const openRow = (id: string) => ({ open: opened === id, onOpenChange: (on: boolean) => setOpened(on ? id : '') });

  return (
    <div className="space-y-6" data-testid="calendars-settings">
      <Group title="Your calendars">
        <Row line="calendar" label="Personal" hint="Kept in Harbour" value={me?.name} {...openRow('personal')}>
          <div className="-mx-3.5 divide-y divide-[var(--line)] border-t border-[var(--line)] max-sm:mx-0">
            <Row line="smartphone" label="On a phone" href="/settings/devices" value="Phones and apps" />
            <Row line="hidden" label="Who sees it" href="/settings/sharing" value="Who sees what" />
          </div>
        </Row>
        {work.map((feed) => (
          <Row key={feed.id} line="work" label={feed.label} hint="Work feed · only you" value={stateOf(feed).words} testId="work-feed-row" {...openRow(feed.id)}>
            <WorkFeed connector={feed} onGone={() => setOpened('')} />
          </Row>
        ))}
        {feeds.map((feed) => (
          <Row key={feed.id} line="copylink" label={feed.label} hint={feed.feedFor === 'family' ? 'From a link · family' : 'From a link · yours'} value={stateOf(feed).words} testId="calendar-feed-row" {...openRow(feed.id)}>
            {feed.full ? (
              <FeedCard connector={feed} onGone={() => setOpened('')} testId="calendar-feed" removeWords="The calendar itself is not changed.">
                <Rename connector={feed} />
              </FeedCard>
            ) : (
              <Others connector={feed} />
            )}
          </Row>
        ))}
        {!loaded && !forbidden && !failed ? <Row label="Loading…" /> : null}
      </Group>
      {failed ? <Note role="alert">The calendars from links could not be loaded. Try again in a moment.</Note> : null}

      {forbidden ? null : (
        <Group title="Add">
          <Row line="copylink" label="From a link" hint="School, club, holidays" onClick={() => setDialog('link')} />
          <Row line="work" label="Work calendar" hint="Shown as busy time" open={addingWork} onOpenChange={setAddingWork}>
            <AddFeed
              first={work.length === 0}
              onCancel={() => setAddingWork(false)}
              onDone={(id) => {
                setAddingWork(false);
                setOpened(id);
              }}
            />
          </Row>
          <Row line="upload" label="Import a file" hint=".ics, added once" onClick={() => setDialog('file')} />
        </Group>
      )}
      {dialog === 'link' ? <SubscribeDialog onClose={() => setDialog(null)} /> : null}
      {dialog === 'file' ? <ImportCalendarDialog onClose={() => setDialog(null)} /> : null}
    </div>
  );
}
