/**
 * @file MailOnlySignIn.tsx
 * @description Onboarding step 5 for an address with no calendar or contacts server (Something else): only the mail account is made (`POST /api/mail/accounts`, whose sign-in test says what is wrong in words). The password typed on the address screen lives in memory on the way here and is tried at once; it is never saved, so after a reload (or on another device) the screen asks for it again instead of trying an empty one. When the sign-in fails, the password can be typed again here, and "Change the address or password" goes back to the address screen.
 * Used by: SignInStep.
 */
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { Input } from '@frameer/components';
import { createAccount, signInFailure } from '@/api/mailApi';
import { failureWords } from '@/lib/mailAccounts';
import { useRefusedField } from '@/ui/useRefusedField';
import { Ghost, Lead, Primary, Problem } from '../StepFrame';

interface Props {
  address: string;
  name: string;
  /** The password typed on the address screen; empty after a reload. */
  password: string;
  onDone: (problem: string) => void;
  /** Back to the address screen. */
  onEdit: () => void;
}

/** What a refused password means (POST /api/mail/accounts names it). */
const PASSWORD_FIELDS = { password: 'Enter the password of this address.' };
const ADDRESS_WORDS = { address: 'Harbour cannot add this address. Use Change the address or password to correct it.' };

export function MailOnlySignIn({ address, name, password: carried, onDone, onEdit }: Props) {
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(carried !== '');
  const [error, setError] = useState('');
  const tried = useRef(false);
  const refused = useRefusedField(PASSWORD_FIELDS, { words: ADDRESS_WORDS });
  const { fail, clear } = refused;

  const add = useCallback(
    (secret: string) => {
      setBusy(true);
      setError('');
      createAccount({ address, name, password: secret, home: false })
        .then(() => onDone(''))
        .catch((cause: unknown) => {
          const failure = signInFailure(cause);
          if (failure) clear();
          setError(failure ? failureWords(failure) : (fail(cause, 'Harbour could not add this mail account.') ?? ''));
          setPassword('');
          setBusy(false);
        });
    },
    [address, name, onDone, fail, clear],
  );

  // The password carried from the address screen is tried once, without asking again.
  useEffect(() => {
    if (tried.current || carried === '') return;
    tried.current = true;
    add(carried);
  }, [carried, add]);

  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (password !== '') add(password);
  };

  if (busy) {
    return (
      <p role="status" className="text-sm text-[var(--ink-2)]">
        Adding {address}…
      </p>
    );
  }
  return (
    <form onSubmit={submit} aria-label="Add your mail" className="flex flex-col gap-3">
      {error ? <Problem>{error}</Problem> : refused.said('password') ? null : <Lead>Harbour does not keep the password you typed for {address}. Type it once more to add your mail.</Lead>}
      <Input {...refused.mark('password')} error={refused.said('password')} type="password" label="Password for this address" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" placeholder="Your mail password" />
      <Primary onClick={() => submit()} disabled={password === ''}>
        Add my mail
      </Primary>
      <Ghost onClick={onEdit}>Change the address or password</Ghost>
    </form>
  );
}
