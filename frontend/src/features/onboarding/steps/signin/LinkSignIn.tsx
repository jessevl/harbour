/**
 * @file LinkSignIn.tsx
 * @description Onboarding step 5 for "A link to a calendar": the link someone shared (a work calendar, a school's). `POST /api/connect/ics` for this person only; a link that is not a calendar is said so in words.
 * Used by: SignInStep.
 */
import { useState, type FormEvent } from 'react';
import { Input } from '@frameer/components';
import { connectFeed } from '@/api/connectorsApi';
import { FEED_FIELDS } from '@/lib/connectors';
import { useRefusedField } from '@/ui/useRefusedField';
import { Lead, Primary, Problem } from '../StepFrame';

export function LinkSignIn({ onDone }: { onDone: (problem: string) => void }) {
  const [url, setUrl] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField(FEED_FIELDS);

  const submit = async (event?: FormEvent) => {
    event?.preventDefault();
    setBusy(true);
    setError('');
    try {
      await connectFeed({ url: url.trim(), for: 'me' });
      onDone('');
    } catch (cause) {
      setError(refused.fail(cause, 'That link did not give a calendar.') ?? '');
      setBusy(false);
    }
  };
  return (
    <form onSubmit={(e) => void submit(e)} aria-label="Add a calendar link" className="flex flex-col gap-3">
      <Lead>Paste the link to the calendar (it starts with https or webcal). Harbour checks it now and then, and never changes it.</Lead>
      {error ? <Problem>{error}</Problem> : null}
      <Input {...refused.mark('url')} error={refused.said('url')} type="url" label="Calendar link" value={url} onChange={(e) => setUrl(e.target.value)} autoCapitalize="none" spellCheck={false} placeholder="https://" />
      <Primary onClick={() => void submit()} disabled={url.trim() === ''} busy={busy}>
        Add the calendar
      </Primary>
    </form>
  );
}
