/**
 * @file LoginForm.tsx
 * @description The signed-out screen: sign in with e-mail and password. There is no sign-up (people join a household by invitation) and no password reset by e-mail (a Harbour server has no mail server): the page says to ask the person who runs the server, named by HARBOUR_CONTACT when it is set (the config's `contact`), who resets it in Yard or with HARBOUR_RESET_ADMIN_PASSWORD. `onSignedIn` runs after a sign-in (the root layout sends a person whose onboarding is in progress there).
 *
 * Uses Frameer's shared sign-in parts (AuthEmailInput, KeepSignedIn, AuthHint).
 * Used by: the root layout when nobody is signed in.
 */
import { useEffect, useState, type FormEvent } from 'react';
import { Button, Input, Spinner, toastError } from '@frameer/components';
import { requestErrorMessage, useAuthStore } from '@/stores/authStore';
import { useConfigStore } from '@/stores/configStore';
import { AuthEmailInput, AuthHint, ContinueWithYard, FormError, KeepSignedIn } from '@frameer/shell/parts';
import { useSuiteInfo } from '@/stores/suiteStore';
import { AuthShell } from './AuthShell';
import { startYardSignIn } from './yardSignIn';

const AUTO_KEY = 'harbour-yard-auto';

function Submit({ busy, busyLabel, children, disabled }: { busy: boolean; busyLabel: string; children: string; disabled: boolean }) {
  return (
    <Button type="submit" variant="primary" size="md" className="w-full" disabled={busy || disabled}>
      {busy ? (
        <>
          <Spinner size={16} />
          {busyLabel}
        </>
      ) : (
        children
      )}
    </Button>
  );
}

export function LoginForm({ onSignedIn }: { onSignedIn?: () => void } = {}) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  // Checked: the session survives closing the browser.
  const [keepSignedIn, setKeepSignedIn] = useState(true);
  const { isLoading, error, login } = useAuthStore();
  const contact = useConfigStore((state) => state.config.contact);

  const signIn = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await login(email, password, keepSignedIn);
      onSignedIn?.();
    } catch (err) {
      toastError(requestErrorMessage(err, 'Sign-in failed. Check your e-mail address and password.'));
    }
  };

  const suite = useSuiteInfo();
  // Under Yard there are no invitations: people come from Yard and nobody, the owner included, has a password sign-in.
  const managed = suite.managed;

  // On a public name (Yard's gate) nobody is signed in and the only way in is Yard: go there once per tab. A refusal or
  // an error comes back to this page and must not loop; the button stays for a retry.
  const autoYard = managed && suite.public;
  useEffect(() => {
    if (!autoYard || sessionStorage.getItem(AUTO_KEY)) return;
    sessionStorage.setItem(AUTO_KEY, '1');
    startYardSignIn(suite.yardUrl, suite.clientId);
  }, [autoYard, suite.yardUrl, suite.clientId]);
  const forgot = contact ? `Forgot your password? Ask the person who runs this server (${contact}) to reset it.` : 'Forgot your password? Ask the person who runs this server to reset it.';

  const passwordForm = (
    <form onSubmit={(e) => void signIn(e)} className="space-y-4">
      <FormError message={error} className="mb-4" />
      <AuthEmailInput value={email} onChange={setEmail} autoFocus />
      <Input type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
      <KeepSignedIn checked={keepSignedIn} onChange={setKeepSignedIn} />
      <Submit busy={isLoading} busyLabel="Signing in…" disabled={!email.trim() || !password}>
        Sign in
      </Submit>
      <AuthHint small>{forgot}</AuthHint>
      <AuthHint>New here? Ask the person who set up Harbour for an invitation link.</AuthHint>
    </form>
  );

  if (managed) {
    return (
      <AuthShell title="Welcome back" subtitle="Sign in to your household with Yard.">
        <div className="space-y-5" data-testid="managed-sign-in">
          <ContinueWithYard onClick={() => startYardSignIn(suite.yardUrl, suite.clientId)} hint="Signed in to Yard: one tap." />
        </div>
      </AuthShell>
    );
  }

  return (
    <AuthShell title="Welcome back" subtitle="Sign in to your household on this server.">
      {passwordForm}
    </AuthShell>
  );
}
