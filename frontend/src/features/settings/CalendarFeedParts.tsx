/**
 * @file CalendarFeedParts.tsx
 * @description The parts of Settings › Calendars that open in a row: Add a work calendar from an ICS link (the link and a name; a refused field says why under it), a work feed (its fields, the short Office 365 note, and "Who sees what" and History on two tabs), a new name for a calendar followed from a link, and a family calendar another adult added (its state and Remove, since any adult may remove it).
 * Used by: CalendarsSettings.
 */
import { useState } from 'react';
import { Input, toastError, toastSuccess } from '@frameer/components';
import type { Connector } from '@/api/connectorsTypes';
import { nowIn } from '@/lib/calendarDates';
import { FEED_FIELDS, stateOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { PRIMARY_BUTTON, QUIET_BUTTON } from '@/ui/connect/buttons';
import { useRefusedField } from '@/ui/useRefusedField';
import { FeedCard, RemoveFeed } from './FeedCard';
import { FeedHistory } from './FeedHistory';
import { WhoSees } from './WhoSees';

export function AddFeed({ first, onDone, onCancel }: { first: boolean; onDone: (id: string) => void; onCancel?: () => void }) {
  const [url, setUrl] = useState('');
  const [name, setName] = useState('Work');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const refused = useRefusedField(FEED_FIELDS);

  const submit = async () => {
    setBusy(true);
    setMessage('');
    try {
      const id = await useConnectorsStore.getState().addFeed({ url: url.trim(), name: name.trim() || 'Work', for: 'me', schedule: { every: '30m', during: 'workdays' } });
      toastSuccess('Work calendar added');
      onDone(id);
    } catch (error) {
      setMessage(refused.fail(error, 'That link did not work.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      aria-label="Add a work calendar feed"
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      {first ? <p className="text-[12.5px] text-[var(--ink-2)]">Outlook on the web: Settings › Calendar › Shared calendars › Publish, then copy the ICS link.</p> : null}
      <Input {...refused.mark('url')} error={refused.said('url')} id="feed-url" label="Calendar link" type="text" autoComplete="off" placeholder="https://outlook.office365.com/owa/calendar/…/calendar.ics" value={url} onChange={(event) => setUrl(event.target.value)} />
      <Input {...refused.mark('name')} error={refused.said('name')} id="feed-name" label="Name" value={name} onChange={(event) => setName(event.target.value)} />
      {message ? <p role="alert" className="text-[13.5px]">{message}</p> : null}
      <div className="flex gap-2">
        <button type="submit" className={PRIMARY_BUTTON} disabled={busy || url.trim() === ''}>{busy ? 'Adding…' : 'Add the feed'}</button>
        {onCancel ? <button type="button" className={QUIET_BUTTON} onClick={onCancel}>Cancel</button> : null}
      </div>
    </form>
  );
}

export function WorkFeed({ connector, onGone }: { connector: Connector; onGone: () => void }) {
  const me = useMePerson();
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const [tab, setTab] = useState<'who' | 'history'>('who');
  const feed = connector.feed;
  const collection = connector.collections.find((c) => c.kind === 'calendar')?.id;

  return (
    <FeedCard
      connector={connector}
      onGone={onGone}
      testId="work-feed"
      removeWords="Your work calendar itself is not changed."
    >
      <p className="text-[12.5px] text-[var(--ink-3)]">Office 365 can lag a few minutes behind.</p>

      <div role="tablist" aria-label="Panel" className="inline-flex gap-0.5 rounded-xl bg-[var(--paper-3)] p-[3px]">
        {(['who', 'history'] as const).map((id) => (
          <button key={id} type="button" role="tab" id={`feed-tab-${id}`} aria-selected={tab === id} aria-controls={`feed-panel-${id}`} onClick={() => setTab(id)} className={`h-[30px] rounded-[9px] px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${tab === id ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)] hover:text-[var(--ink)]'}`}>
            {id === 'who' ? 'Who sees what' : 'History'}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`feed-panel-${tab}`} aria-labelledby={`feed-tab-${tab}`}>
        {tab === 'history' ? (
          <FeedHistory connector={connector.id} version={`${feed?.lastCheckedAt ?? ''}${connector.state}`} />
        ) : collection && me ? (
          <WhoSees key={collection} collection={collection} me={me.id} today={nowIn(tz).date} />
        ) : (
          <p className="text-sm text-[var(--ink-2)]">The calendar of this feed is not ready yet.</p>
        )}
      </div>
    </FeedCard>
  );
}

/** What a refused name means (PATCH /api/connectors/{id} names `label`). */
const RENAME_FIELDS = { label: 'Give it a name of up to 100 characters.' };

export function Rename({ connector }: { connector: Connector }) {
  const [name, setName] = useState(connector.label);
  const refused = useRefusedField(RENAME_FIELDS);
  const save = () => {
    const next = name.trim();
    if (next === '' || next === connector.label) return;
    void useConnectorsStore
      .getState()
      .patch(connector.id, { label: next })
      .then(() => toastSuccess('Renamed'))
      .catch((error: unknown) => {
        const words = refused.fail(error, 'Could not rename it');
        if (words) toastError(words);
      });
  };
  return (
    <form
      aria-label="Rename the calendar"
      className="flex items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <div className="min-w-0 flex-1">
        <Input {...refused.mark('label')} error={refused.said('label')} id={`rename-${connector.id}`} label="Name" value={name} onChange={(event) => setName(event.target.value)} />
      </div>
      <button type="submit" className={QUIET_BUTTON} disabled={name.trim() === '' || name.trim() === connector.label}>Rename</button>
    </form>
  );
}

export function Others({ connector }: { connector: Connector }) {
  const { words } = stateOf(connector);
  return (
    <div className="space-y-3" data-testid="family-feed-short">
      <p className="text-[13px] text-[var(--ink-2)]">
        <span role="status" className="mr-2 rounded-full bg-[var(--paper-3)] px-2.5 py-0.5 text-xs font-medium text-[var(--ink)]">{words}</span>
        Added by someone else for the whole household.
      </p>
      <RemoveFeed connector={connector} words="It is gone for everyone in the household." onGone={() => undefined} />
    </div>
  );
}
