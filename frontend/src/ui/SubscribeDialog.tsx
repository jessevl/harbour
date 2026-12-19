/**
 * @file SubscribeDialog.tsx
 * @description "Add a calendar from a link": the link (https or webcal), its name, whether it is for Me or for the Family (the Family is for adults), its colour and how often Harbour checks it. A feed made here is read-only; for Me it follows the person's usual rules for who sees their events, for the Family the whole household reads it. A work calendar is added under Settings, Work ICS feed, and stays private.
 * Used by: CalendarPane ("Add a calendar from a link") and Settings › Calendars from links. It lives in ui because two features open it.
 */
import { useState } from 'react';
import { AdaptiveDialog, Input, Segmented, toastSuccess } from '@frameer/components';
import { HUES, type Hue } from '@/api';
import type { FeedFor } from '@/api/connectorsTypes';
import { EVERY_CHOICES, FEED_FIELDS } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useMePerson } from '@/stores/mePerson';
import { PRIMARY_BUTTON, QUIET_BUTTON } from './connect/buttons';
import { HuePicker } from './HuePicker';
import { useRefusedField } from './useRefusedField';

const FIRST_HUE: Hue = HUES.includes('green') ? 'green' : (HUES[0] ?? 'gray');

const WHOSE: ReadonlyArray<{ id: FeedFor; label: string }> = [
  { id: 'me', label: 'Me' },
  { id: 'family', label: 'Family' },
];

export function SubscribeDialog({ onClose }: { onClose: () => void }) {
  const me = useMePerson();
  const adult = me?.role === 'adult';
  const [url, setUrl] = useState('');
  const [name, setName] = useState('');
  const [whose, setWhose] = useState<FeedFor>('me');
  const [hue, setHue] = useState<Hue>(FIRST_HUE);
  const [every, setEvery] = useState('1h');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const refused = useRefusedField(FEED_FIELDS);

  const submit = async () => {
    setBusy(true);
    setMessage('');
    try {
      await useConnectorsStore.getState().addFeed({ url: url.trim(), name: name.trim() || undefined, for: whose, work: false, hue, schedule: { every, during: 'always' } });
      toastSuccess('Calendar added');
      onClose();
    } catch (error) {
      setMessage(refused.fail(error, 'That link did not work.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  return (
    <AdaptiveDialog onClose={onClose} title="Add a calendar from a link" size="lg">
      <form
        aria-label="Add a calendar from a link"
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <p className="text-[13.5px] leading-[1.5] text-[var(--ink-2)]">
          Paste the link of a calendar you follow, such as a school, a club or a holiday calendar. Harbour keeps a read-only copy and checks it for changes.
        </p>
        <Input {...refused.mark('url')} error={refused.said('url')} id="subscribe-url" label="Calendar link" type="text" autoComplete="off" placeholder="https:// or webcal://…/calendar.ics" value={url} onChange={(event) => setUrl(event.target.value)} />
        <Input {...refused.mark('name')} error={refused.said('name')} id="subscribe-name" label="Name" placeholder="School closed days" value={name} onChange={(event) => setName(event.target.value)} />
        <div className="space-y-1.5">
          <span className="text-[13px] font-medium text-[var(--ink-2)]">Whose calendar</span>
          <div>
            <Segmented
              label="Whose calendar"
              options={WHOSE.filter((o) => adult || o.id === 'me')}
              value={whose}
              onChange={setWhose}
            />
          </div>
          <p className="text-[12.5px] text-[var(--ink-2)]">{whose === 'family' ? 'The whole household sees it. Any adult can remove it.' : 'It follows who you already let see your calendar.'}</p>
        </div>
        <div className="space-y-1.5">
          <span className="text-[13px] font-medium text-[var(--ink-2)]">Colour</span>
          <HuePicker label="Colour" value={hue} onChange={setHue} />
        </div>
        <div className="space-y-1.5">
          <span className="text-[13px] font-medium text-[var(--ink-2)]">Check for changes</span>
          <div>
            <Segmented label="How often" options={EVERY_CHOICES} value={every} onChange={setEvery} />
          </div>
        </div>
        {message ? <p role="alert" className="text-[13.5px]">{message}</p> : null}
        <div className="flex justify-end gap-2">
          <button type="button" className={QUIET_BUTTON} onClick={onClose}>Cancel</button>
          <button type="submit" className={PRIMARY_BUTTON} disabled={busy || url.trim() === ''}>{busy ? 'Adding…' : 'Add the calendar'}</button>
        </div>
      </form>
    </AdaptiveDialog>
  );
}
