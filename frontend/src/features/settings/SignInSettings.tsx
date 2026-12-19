/**
 * @file SignInSettings.tsx
 * @description Settings › Sign-in and security: the password as a row that opens in place (current, new and the new again; typed text asks before the page is left, and a refused field says why under it), the browsers you are signed in on as one row each (browser and system, when it signed in and was last seen, from which address) with its Sign out, and Sign out everywhere as the last, red row, which asks first. Under Yard the password and two-step sign-in are Yard's: the row leads there. Device passwords are on Phones and apps; Sign out everywhere leaves them.
 * Used by: the settings page.
 */
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Input, toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { endSession, getSessions, type BrowserSession } from '@/api/sessionsApi';
import { sessionLine, sessionTitle } from '@/lib/securityWords';
import { requestErrorMessage, useAuthStore } from '@/stores/authStore';
import { useMePerson } from '@/stores/mePerson';
import { useSuiteInfo } from '@/stores/suiteStore';
import { Group, Note, Row } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';

const MIN_PASSWORD = 10;

/** What a refused field of the password change means. */
const PASSWORD_FIELDS = {
  oldPassword: 'That is not your current password.',
  password: `Choose a new password of ${MIN_PASSWORD} to 71 characters.`,
};

function PasswordForm({ onDone }: { onDone: () => void }) {
  const changePassword = useAuthStore((s) => s.changePassword);
  const [old, setOld] = useState('');
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(PASSWORD_FIELDS);
  useUnsavedText('password', old !== '' || next !== '' || again !== '');

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (next.length < MIN_PASSWORD) return toastError(`The new password needs at least ${MIN_PASSWORD} characters`);
    if (next !== again) return toastError('The new passwords do not match');
    setBusy(true);
    try {
      await changePassword(old, next);
      setOld('');
      setNext('');
      setAgain('');
      toastSuccess('Password changed');
      onDone();
    } catch (error) {
      const words = refused.fail(error, 'Could not change the password');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form aria-label="Change the password" onSubmit={(event) => void submit(event)} className="space-y-2.5">
      <Input {...refused.mark('oldPassword')} error={refused.said('oldPassword')} label="Current password" type="password" value={old} onChange={(event) => setOld(event.target.value)} autoComplete="current-password" />
      <div className="grid gap-2.5 sm:grid-cols-2">
        <Input {...refused.mark('password')} error={refused.said('password')} label="New password" type="password" value={next} onChange={(event) => setNext(event.target.value)} autoComplete="new-password" />
        <Input label="New password again" type="password" value={again} onChange={(event) => setAgain(event.target.value)} autoComplete="new-password" />
      </div>
      <div className="flex justify-end">
        <button type="submit" className={SAVE_BUTTON} disabled={busy || old === '' || next === '' || again === ''}>
          {busy ? 'Changing…' : 'Change password'}
        </button>
      </div>
    </form>
  );
}

function askSignOutEverywhere(signOutEverywhere: () => Promise<void>) {
  useConfirmStore.getState().requestConfirm({
    title: 'Sign out everywhere?',
    message: 'Every browser, this one too, must sign in again. Changes not sent yet from this device are dropped. Device passwords stay.',
    confirmLabel: 'Sign out everywhere',
    variant: 'danger',
    onConfirm: () => {
      signOutEverywhere().catch((cause: unknown) => toastError(requestErrorMessage(cause, 'Could not sign out everywhere')));
    },
  });
}

export function SignInSettings() {
  const me = useMePerson();
  const signOut = useAuthStore((s) => s.signOut);
  const signOutEverywhere = useAuthStore((s) => s.signOutEverywhere);
  const suite = useSuiteInfo();
  const [sessions, setSessions] = useState<BrowserSession[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const load = useCallback(
    () =>
      getSessions().then(
        (list) => {
          setSessions(list);
          setError(null);
        },
        (cause: unknown) => setError(requestErrorMessage(cause, 'Could not load where you are signed in')),
      ),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);

  const end = (session: BrowserSession) => {
    if (session.current) return signOut();
    void endSession(session.id)
      .then(() => toastSuccess(`${sessionTitle(session)} is signed out`))
      .catch((cause: unknown) => toastError(requestErrorMessage(cause, 'Could not sign that browser out')))
      .finally(() => void load());
  };
  const yardAccount = `${suite.yardUrl}/account`;

  return (
    <div className="space-y-6" data-testid="security-settings">
      <Group title="Sign-in">
        {suite.managed ? (
          <Row line="key" label={me?.owner ? 'Two-step sign-in' : 'Password and two-step'} hint="Change in Yard" value="In Yard" href={yardAccount} external testId="locked-row" />
        ) : (
          <Row line="key" label="Password" value="••••••••••" open={passwordOpen} onOpenChange={setPasswordOpen}>
            <PasswordForm onDone={() => setPasswordOpen(false)} />
          </Row>
        )}
      </Group>

      <Group title="Signed in on" label="Signed-in browsers">
        {(sessions ?? []).map((session) => {
          const title = sessionTitle(session);
          return (
            <Row
              key={session.id}
              testId="session-row"
              line={/phone|android|iphone|ipad/i.test(title) ? 'smartphone' : 'monitor'}
              label={
                <>
                  {title}
                  {session.current ? <span className="ml-2 text-[12px] text-[var(--ink-2)]">This browser</span> : null}
                </>
              }
              hint={sessionLine(session)}
              control={
                <button type="button" onClick={() => end(session)} aria-label={session.current ? 'Sign out of this browser' : `Sign out ${title}`} className={ROW_BUTTON}>
                  Sign out
                </button>
              }
            />
          );
        })}
        {sessions === null && !error ? <Row label="Loading…" /> : null}
        {error ? <Row label={error} /> : null}
        <Row line="logout" danger label="Sign out everywhere" onClick={() => askSignOutEverywhere(signOutEverywhere)} />
      </Group>
      {error ? (
        <Note role="alert">
          <button type="button" className="underline underline-offset-2" onClick={() => void load()}>
            Try again
          </button>
        </Note>
      ) : null}
    </div>
  );
}
