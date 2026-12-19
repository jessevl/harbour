/**
 * @file InvitePage.tsx
 * @description The page behind an invitation link: "Welcome, Mila. Jelle set up Harbour for your family." with the person's avatar, then an e-mail address and a password, typed twice. Accepting signs the person in and opens onboarding (an adult brings in mail, calendar and contacts there). A link that is unknown, used or expired gets a calm message instead. When someone is already signed in on the device, the page first says who and asks: joining signs them out here and empties the device, so their changes not sent yet are counted and the page warns that they are lost, as signing out does; they can stay signed in instead. Joining then loads the app afresh, so nothing of theirs stays in memory.
 * Used by: routes/invite.$token.tsx.
 */
import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button, ChromeIcon, Input } from '@frameer/components';
import { acceptInvitation, getInvitation, isNotFoundError, type InvitationInfo } from '@/api';
import { FormError } from '@frameer/shell/parts';
import { AuthShell } from '@/features/auth/AuthShell';
import { requestErrorMessage, unsentChanges, useAuthStore, type Me } from '@/stores/authStore';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { useRefusedField } from '@/ui/useRefusedField';

const MIN_PASSWORD = 10;

/** What a refused field means (POST /api/invitations/{token}/accept names it). */
const ACCEPT_FIELDS = {
  email: 'Enter your whole e-mail address, such as you@example.org.',
  password: `Choose a password of ${MIN_PASSWORD} to 71 characters.`,
};

type Lookup = { status: 'loading' } | { status: 'found'; invitation: InvitationInfo } | { status: 'gone' } | { status: 'failed'; message: string };

/** The sentence under the greeting. */
function welcomeLine(invitation: InvitationInfo): string {
  const by = invitation.invitedBy || 'Someone at home';
  return `${by} set up Harbour for your family.`;
}

/** "3 changes" or "1 change". */
function changesWord(count: number): string {
  return count === 1 ? '1 change' : `${count} changes`;
}

/** The question before another person's session is replaced: who is signed in, what joining does to them, and a way to stay. */
function SignedInQuestion({ me, newcomer, unsent, onStay, onSwitch }: { me: Me; newcomer: string; unsent: number; onStay: () => void; onSwitch: () => void }) {
  return (
    <section aria-labelledby="invite-signed-in" className="space-y-3">
      <h2 id="invite-signed-in" className="text-base font-semibold text-[var(--ink)]">
        {me.name} is signed in on this device
      </h2>
      <p className="text-sm text-[var(--ink-2)]">
        Joining as {newcomer} signs {me.name} out here and empties this device of what it keeps for them.
      </p>
      {unsent > 0 ? (
        <p className="text-sm text-[var(--ink)]">
          {me.name} has {changesWord(unsent)} not sent yet. Joining drops {unsent === 1 ? 'it' : 'them'}. Stay signed in and {unsent === 1 ? 'it goes' : 'they go'} out when the connection is back.
        </p>
      ) : null}
      <div className="flex flex-col gap-2 pt-1">
        <Button variant="primary" size="md" className="w-full" onClick={onSwitch}>
          {unsent > 0 ? `Drop ${unsent === 1 ? 'it' : 'them'} and join as ${newcomer}` : `Sign ${me.name} out and join as ${newcomer}`}
        </Button>
        <Button variant="secondary" size="md" className="w-full" onClick={onStay}>
          Stay signed in as {me.name}
        </Button>
      </div>
    </section>
  );
}

export function InvitePage({ token }: { token: string }) {
  const navigate = useNavigate();
  const [lookup, setLookup] = useState<Lookup>({ status: 'loading' });
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const refused = useRefusedField(ACCEPT_FIELDS);
  // Who is signed in on this device, if anyone. The form does not wait for the session to be read (a slow server config must not hold a new person up); a session found while the form is shown turns it into the question.
  const me = useAuthStore((s) => s.me);
  const [unsent, setUnsent] = useState(0);
  const [switchAgreed, setSwitchAgreed] = useState(false);
  // Set once this page signed the new person in: their own session is not someone to ask about.
  const [joined, setJoined] = useState(false);

  useEffect(() => {
    if (!me) return;
    let cancelled = false;
    void unsentChanges().then((count) => !cancelled && setUnsent(count));
    return () => {
      cancelled = true;
    };
  }, [me]);

  useEffect(() => {
    let cancelled = false;
    getInvitation(token)
      .then((invitation) => !cancelled && setLookup({ status: 'found', invitation }))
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
    if (password.length < MIN_PASSWORD) return setError(`The password needs at least ${MIN_PASSWORD} characters`);
    if (password !== repeat) return setError('The two passwords do not match');
    setBusy(true);
    try {
      const accept = () => acceptInvitation(token, email.trim().toLowerCase(), password);
      if (me) {
        // Someone else's session on this device ends here (they agreed above): the app starts afresh as the new person.
        await useAuthStore.getState().switchPerson(accept, '/onboarding');
        return;
      }
      await accept();
      setJoined(true);
      useAuthStore.getState().adoptSession();
      await navigate({ to: '/onboarding' });
    } catch (err) {
      setError(refused.fail(err, 'Could not accept the invitation'));
    } finally {
      setBusy(false);
    }
  };

  if (lookup.status === 'loading') {
    return (
      <AuthShell title="One moment">
        <p role="status" className="text-sm text-[var(--ink-2)]">
          Opening your invitation…
        </p>
      </AuthShell>
    );
  }
  if (lookup.status === 'gone') {
    return (
      <AuthShell title="This link has done its job" subtitle="It may have been used already, or it has expired.">
        <p className="text-sm text-[var(--ink-2)]">Ask the person who set up Harbour for a new invitation link. If you already have an account, you can sign in instead.</p>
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

  const { invitation } = lookup;
  if (me && !switchAgreed && !joined) {
    return (
      <AuthShell title={`Welcome, ${invitation.person.name}.`} subtitle={welcomeLine(invitation)}>
        <SignedInQuestion me={me} newcomer={invitation.person.name} unsent={unsent} onStay={() => void navigate({ to: '/' })} onSwitch={() => setSwitchAgreed(true)} />
      </AuthShell>
    );
  }
  return (
    <AuthShell title={`Welcome, ${invitation.person.name}.`} subtitle={welcomeLine(invitation)}>
      <form onSubmit={(e) => void submit(e)} className="space-y-4" aria-label="Accept the invitation">
        <div className="flex items-center gap-3">
          <PersonAvatar initial={invitation.person.initial} hue={invitation.person.hue} size={56} label={invitation.person.name} />
          <p className="text-sm text-[var(--ink-2)]">Choose the e-mail address and password you will sign in with{invitation.householdName ? ` to ${invitation.householdName}` : ''}.</p>
        </div>
        <FormError message={error} className="mb-4" />
        <Input {...refused.mark('email')} error={refused.said('email')} type="email" label="Email address" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} required autoFocus />
        <Input {...refused.mark('password')} error={refused.said('password')} type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required />
        <Input type="password" label="Repeat the password" value={repeat} onChange={(e) => setRepeat(e.target.value)} autoComplete="new-password" required />
        <p className="text-xs text-[var(--ink-2)]">At least {MIN_PASSWORD} characters.</p>
        <Button type="submit" variant="primary" size="md" className="w-full" disabled={busy || !email.trim() || !password || !repeat}>
          {busy ? <ChromeIcon name="loader" className="h-4 w-4 animate-spin" /> : null}
          Join the household
        </Button>
      </form>
    </AuthShell>
  );
}
