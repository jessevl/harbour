/**
 * @file ClaimPage.tsx
 * @description The page behind the setup link Yard hands over: the household and the first admin already exist, so the person only sees "Welcome, Jelle" with the address and household they were set up with, chooses a password (typed twice; under Yard there is none to choose and one button opens Harbour), is signed in and lands in the first-run flow. A link that is unknown, used or expired gets a calm message instead.
 * Used by: routes/claim.$token.tsx.
 */
import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button, ChromeIcon, Input } from '@frameer/components';
import { acceptClaim, getClaim, isNotFoundError, type ClaimInfo } from '@/api';
import { FormError } from '@frameer/shell/parts';
import { AuthShell } from '@/features/auth/AuthShell';
import { requestErrorMessage, useAuthStore } from '@/stores/authStore';
import { useRefusedField } from '@/ui/useRefusedField';

const MIN_PASSWORD = 10;

/** What a refused password means (POST /api/claim/{token}/accept names it). */
const CLAIM_FIELDS = { password: `Choose a password of ${MIN_PASSWORD} to 71 characters.` };

type Lookup = { status: 'loading' } | { status: 'found'; claim: ClaimInfo } | { status: 'gone' } | { status: 'failed'; message: string };

export function ClaimPage({ token }: { token: string }) {
  const navigate = useNavigate();
  const [lookup, setLookup] = useState<Lookup>({ status: 'loading' });
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const refused = useRefusedField(CLAIM_FIELDS);

  useEffect(() => {
    let cancelled = false;
    getClaim(token)
      .then((claim) => !cancelled && setLookup({ status: 'found', claim }))
      .catch((err: unknown) => {
        if (cancelled) return;
        // 404 is the server's answer for unknown, used and expired alike.
        setLookup(isNotFoundError(err) ? { status: 'gone' } : { status: 'failed', message: requestErrorMessage(err, 'Harbour did not answer.') });
      });
    return () => {
      cancelled = true;
    };
  }, [token]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    const managed = lookup.status === 'found' && lookup.claim.managed;
    if (!managed && password.length < MIN_PASSWORD) return setError(`The password needs at least ${MIN_PASSWORD} characters`);
    if (!managed && password !== repeat) return setError('The two passwords do not match');
    setBusy(true);
    try {
      await acceptClaim(token, managed ? undefined : password);
      useAuthStore.getState().adoptSession();
      await navigate({ to: '/onboarding' });
    } catch (err) {
      setError(refused.fail(err, 'Could not finish setting up'));
    } finally {
      setBusy(false);
    }
  };

  if (lookup.status === 'loading') {
    return (
      <AuthShell title="One moment">
        <p role="status" className="text-sm text-[var(--ink-2)]">
          Opening your setup link…
        </p>
      </AuthShell>
    );
  }
  if (lookup.status === 'gone') {
    return (
      <AuthShell title="This link has done its job" subtitle="It may have been used already, or it has expired after an hour.">
        <p className="text-sm text-[var(--ink-2)]">If Harbour is already set up, sign in instead. If you forgot the password, ask the person who runs this server to reset it.</p>
        <Button variant="secondary" className="mt-4" onClick={() => void navigate({ to: '/' })}>
          Go to sign in
        </Button>
      </AuthShell>
    );
  }
  if (lookup.status === 'failed') {
    return (
      <AuthShell title="Harbour did not answer" subtitle="Check that you are on the home network or online, then try the link again.">
        <p className="text-sm text-[var(--ink-2)]">{lookup.message}</p>
      </AuthShell>
    );
  }

  const { claim } = lookup;
  const managed = claim.managed;
  const ready = `${claim.householdName || 'Harbour'} is ready.`;
  return (
    <AuthShell title={`Welcome, ${claim.name}.`} subtitle={`${ready} ${managed ? 'You sign in with Yard from now on.' : 'Choose a password to finish.'}`}>
      <form onSubmit={(e) => void submit(e)} className="space-y-4" aria-label="Finish setting up">
        <Input type="email" label="Email address" value={claim.email} readOnly autoComplete="username" />
        <FormError message={error} className="mb-4" />
        {!managed && (
          <>
            <Input {...refused.mark('password')} error={refused.said('password')} type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required autoFocus />
            <Input type="password" label="Repeat the password" value={repeat} onChange={(e) => setRepeat(e.target.value)} autoComplete="new-password" required />
            <p className="text-xs text-[var(--ink-2)]">At least {MIN_PASSWORD} characters.</p>
          </>
        )}
        <Button type="submit" variant="primary" size="md" className="w-full" disabled={busy || (!managed && (!password || !repeat))}>
          {busy ? <ChromeIcon name="loader" className="h-4 w-4 animate-spin" /> : null}
          Open Harbour
        </Button>
      </form>
    </AuthShell>
  );
}
