/**
 * @file PasswordSignIn.tsx
 * @description Onboarding step 5 for iCloud (an app-specific password) and for any other CalDAV server found from the typed address (the address's own password): `POST /api/connect/icloud` or `/api/connect/caldav` with what the person chose. With a password already typed (Something else) it signs in at once; a refused password stays on this screen with the server's words (Apple's refusal) or the field marked with what to type, and an empty field, nothing stored; a refused server address, typed on the address screen, says what to change there. For iCloud it explains where the app-specific password is made and asks "Also add my iCloud mail", ticked by default: the mail account is made only when it is ticked.
 * Used by: SignInStep.
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Input } from '@frameer/components';
import { connectWithPassword } from '@/api/connectorsApi';
import type { Purpose } from '@/api/connectorsTypes';
import { SIGN_IN_FIELDS } from '@/lib/connectors';
import { useRefusedField } from '@/ui/useRefusedField';
import { Lead, Note, Primary, Problem } from '../StepFrame';

interface Props {
  provider: 'icloud' | 'caldav';
  purpose: Purpose;
  /** The address to sign in with; empty asks for it (iCloud). */
  email: string;
  /** A server typed by hand under "Enter server details", else empty. */
  server: string;
  /** A password typed on an earlier step, tried once without asking again. */
  carried: string;
  onDone: (problem: string) => void;
}

export function PasswordSignIn({ provider, purpose, email: given, server, carried, onDone }: Props) {
  const [email, setEmail] = useState(given);
  const [password, setPassword] = useState('');
  const [alsoMail, setAlsoMail] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const tried = useRef(false);
  const icloud = provider === 'icloud';
  const askEmail = icloud || given === '';
  const { server: serverWords, email: emailWords, ...shown } = SIGN_IN_FIELDS;
  const refused = useRefusedField(askEmail ? { ...shown, email: emailWords ?? '' } : shown, {
    words: { server: `The server address under “Enter server details” does not work. ${serverWords ?? ''} Go back to change it.`, email: `Harbour cannot sign in with ${given}. Go back to change the address.` },
  });

  const signIn = async (address: string, secret: string) => {
    setBusy(true);
    setError('');
    try {
      const { error: problem } = await connectWithPassword(provider, { email: address.trim().toLowerCase(), password: secret.trim(), ...(server ? { server } : {}) }, provider === 'icloud' ? { ...purpose, mail: alsoMail } : purpose);
      onDone(problem);
    } catch (cause) {
      setError(refused.fail(cause, icloud ? 'Apple did not accept this app-specific password.' : 'The server did not accept this password.') ?? '');
      setPassword('');
      setBusy(false);
    }
  };

  useEffect(() => {
    if (tried.current || carried === '' || given === '') return;
    tried.current = true;
    void signIn(given, carried);
    // Runs once, for the password carried over from the address screen.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void signIn(email, password);
  };
  return (
    <form onSubmit={submit} aria-label={icloud ? 'Sign in to iCloud' : 'Sign in'} className="flex flex-col gap-3">
      <Lead>{icloud ? 'iCloud does not take your Apple ID password here. Make an app-specific password and paste it below.' : `Harbour found a calendar and contacts server for ${given}. It signs in with the password of that address.`}</Lead>
      {error ? <Problem>{error}</Problem> : null}
      {busy && error === '' ? <p role="status" className="text-sm text-[var(--ink-2)]">Signing in…</p> : null}
      {askEmail ? <Input {...refused.mark('email')} error={refused.said('email')} type="email" label="Email address" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} /> : null}
      <Input {...refused.mark('appPassword', 'password')} error={refused.said('appPassword', 'password')} type="password" label={icloud ? 'App-specific password' : 'Password'} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="off" placeholder={icloud ? 'xxxx-xxxx-xxxx-xxxx' : ''} />
      {icloud ? (
        <label className="flex cursor-pointer items-start gap-2.5 text-[13.5px]">
          <input type="checkbox" className="mt-0.5 h-4 w-4 accent-[var(--coral)]" checked={alsoMail} onChange={(event) => setAlsoMail(event.target.checked)} />
          Also add my iCloud mail
        </label>
      ) : null}
      {icloud ? <Note>Make one at account.apple.com under Sign-In and Security, App-Specific Passwords. It looks like xxxx-xxxx-xxxx-xxxx.</Note> : null}
      <Primary onClick={() => void signIn(email, password)} disabled={email.trim() === '' || password.trim() === ''} busy={busy}>
        Sign in
      </Primary>
    </form>
  );
}
