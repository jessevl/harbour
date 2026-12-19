/**
 * @file FeedCard.tsx
 * @description One calendar feed's fields, shown when its row on Settings › Calendars opens: its state with Check now, where it comes from, the link (shown only as host and last segment, with Replace), how often it is checked and during which hours, when it was last checked, and Remove with a plain sentence about what is forgotten. A work feed adds its note and the "who sees what" panel as children, a feed from a link its new name.
 * Used by: the calendars page (work feeds and calendars from links).
 */
import { useState, type ReactNode } from 'react';
import { Input, Segmented, toastError, toastSuccess } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Connector } from '@/api/connectorsTypes';
import { DURING_CHOICES, EVERY_CHOICES, FEED_FIELDS, everyLabel, sourceName, stateOf, whenWords } from '@/lib/connectors';
import { requestErrorMessage } from '@/stores/authStore';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { PRIMARY_BUTTON, QUIET_BUTTON } from '@/ui/connect/buttons';
import { useRefusedField } from '@/ui/useRefusedField';

/** One field of the feed: its name on the left, the value or control on the right (stacked on a phone). */
function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[130px_minmax(0,1fr)] items-center gap-3 py-2 max-sm:grid-cols-1 max-sm:gap-1">
      <span className="text-[13px] text-[var(--ink-2)]">{label}</span>
      <div className="min-w-0 text-[13.5px]">{children}</div>
    </div>
  );
}

function FeedLink({ connector }: { connector: Connector }) {
  const [replacing, setReplacing] = useState(false);
  const [url, setUrl] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const refused = useRefusedField(FEED_FIELDS);
  const replace = async () => {
    setBusy(true);
    setMessage('');
    try {
      await useConnectorsStore.getState().patch(connector.id, { url: url.trim() });
      setReplacing(false);
      setUrl('');
      toastSuccess('The link was replaced');
    } catch (error) {
      setMessage(refused.fail(error, 'That link did not work.') ?? '');
    } finally {
      setBusy(false);
    }
  };
  if (!replacing) {
    return (
      <span className="flex items-center gap-3">
        <span className="min-w-0 flex-1 truncate font-mono text-[12.5px]" data-testid="feed-link">{connector.feed?.display}</span>
        <button type="button" className={QUIET_BUTTON} onClick={() => setReplacing(true)}>Replace</button>
      </span>
    );
  }
  return (
    <form
      aria-label="Replace the feed link"
      className="space-y-2"
      onSubmit={(event) => {
        event.preventDefault();
        void replace();
      }}
    >
      <Input {...refused.mark('url')} error={refused.said('url')} id="feed-new-url" label="New link" autoComplete="off" value={url} onChange={(event) => setUrl(event.target.value)} />
      {message ? <p role="alert" className="text-[13px]">{message}</p> : null}
      <div className="flex gap-2">
        <button type="submit" className={PRIMARY_BUTTON} disabled={busy || url.trim() === ''}>Replace link</button>
        <button type="button" className={QUIET_BUTTON} onClick={() => setReplacing(false)}>Cancel</button>
      </div>
    </form>
  );
}

/** Remove asks first and says what is forgotten; `words` ends the sentence ("Your work calendar itself is not changed."). */
export function RemoveFeed({ connector, words, onGone }: { connector: Connector; words: string; onGone: () => void }) {
  const [asking, setAsking] = useState(false);
  if (!asking) {
    return <button type="button" className="self-start text-[13.5px] text-[var(--coral-ink)] underline underline-offset-2 outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" onClick={() => setAsking(true)}>Remove this feed</button>;
  }
  return (
    <div role="group" aria-label="Remove this feed" className="flex flex-wrap items-center gap-2 rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3 text-[13.5px]">
      <span className="flex-1">Harbour forgets the link and deletes its copy of {connector.label}. {words}</span>
      <button type="button" className={QUIET_BUTTON} onClick={() => setAsking(false)}>Keep it</button>
      <button
        type="button"
        className={PRIMARY_BUTTON}
        onClick={() =>
          void useConnectorsStore
            .getState()
            .disconnect(connector.id, false)
            .then(() => {
              toastSuccess('The feed was removed');
              onGone();
            })
            .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not remove the feed')))
        }
      >
        Remove
      </button>
    </div>
  );
}

interface Props {
  connector: Connector;
  onGone: () => void;
  /** The end of Remove's sentence. */
  removeWords: string;
  testId: string;
  /** What follows the table and comes before Remove: a note, the "who sees what" panel. */
  children?: ReactNode;
}

export function FeedCard({ connector, onGone, removeWords, testId, children }: Props) {
  const [busy, setBusy] = useState(false);
  const feed = connector.feed;
  const { words, tone } = stateOf(connector);
  const change = (patch: { every?: string; during?: string }) =>
    useConnectorsStore
      .getState()
      .patch(connector.id, { schedule: { every: patch.every ?? connector.schedule.every, during: (patch.during ?? connector.schedule.during) === 'always' ? 'always' : 'workdays' } })
      .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not save that')));
  const check = async () => {
    setBusy(true);
    try {
      await useConnectorsStore.getState().syncNow(connector.id);
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not check now'));
    } finally {
      setBusy(false);
    }
  };
  const suggested = feed?.suggestedEvery ? everyLabel(feed.suggestedEvery) : '';

  return (
    <div className="space-y-3" data-testid={testId}>
      <div className="flex flex-wrap items-center gap-2.5">
        <span role="status" data-testid="feed-state" data-tone={tone} className={`mr-auto rounded-full px-2.5 py-0.5 text-xs font-medium ${tone === 'good' ? 'bg-[var(--hue-green-fill)] text-[var(--hue-green-ink)]' : 'bg-[var(--paper-3)] text-[var(--ink)]'}`}>
          {words}
        </span>
        <button type="button" className={QUIET_BUTTON} disabled={busy || connector.state === 'syncing'} onClick={() => void check()}>
          <LineIcon name="sync" size={18} />
          Check now
        </button>
      </div>
      <div className="divide-y divide-[var(--line)]">
        <Field label="Source">
          {sourceName(feed?.display ?? '')} · {feed?.details === 'busy' ? 'free/busy only' : 'all details'}
        </Field>
        <Field label="Link">
          <FeedLink connector={connector} />
        </Field>
        <Field label="Check every">
          <div className="flex flex-col gap-1">
            <Segmented label="Refresh interval" options={EVERY_CHOICES} value={connector.schedule.every} onChange={(every) => void change({ every })} />
            {suggested ? <span className="text-[12.5px] text-[var(--ink-2)]">The feed suggests {suggested}.</span> : null}
          </div>
        </Field>
        <Field label="Only during">
          <Segmented label="Active hours" options={DURING_CHOICES} value={connector.schedule.during} onChange={(during) => void change({ during })} />
        </Field>
        <Field label="Last checked">
          <span data-testid="feed-last-checked">{feed?.lastCheckedAt ? whenWords(feed.lastCheckedAt) : 'not yet'}{feed?.lastChangedAt ? ` · changed ${whenWords(feed.lastChangedAt)}` : ''}</span>
        </Field>
      </div>
      {children}
      <RemoveFeed connector={connector} words={removeWords} onGone={onGone} />
    </div>
  );
}
