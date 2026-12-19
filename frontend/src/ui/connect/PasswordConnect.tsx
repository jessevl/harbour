/**
 * @file PasswordConnect.tsx
 * @description The iCloud card of Connect and the same form for any other CalDAV and CardDAV server: the address, the app-specific password (xxxx-xxxx-xxxx-xxxx for Apple), what to set up (for iCloud "Also add my iCloud mail" is ticked to begin with; the mail account is made only when it stays ticked), and Connect. The server tries the password before it stores anything, so a refused one says so here and leaves nothing behind. The password is cleared from the form as soon as it has been sent.
 * Used by: Settings › Connectors and the connected account panel (Reconnect).
 */
import { useState } from 'react';
import { Input, toastSuccess } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Connector, Purpose } from '@/api/connectorsTypes';
import { DEFAULT_PURPOSE, SIGN_IN_FIELDS, flowProblem, purposeEmpty, purposeOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useRefusedField } from '@/ui/useRefusedField';
import { ConnectShell, Step } from './ConnectShell';
import { PRIMARY_BUTTON } from './buttons';
import { PurposePicker } from './PurposePicker';

export function PasswordConnect({ provider, reconnect, bare }: { provider: 'icloud' | 'caldav'; reconnect?: Connector; bare?: boolean }) {
  const icloud = provider === 'icloud';
  const [email, setEmail] = useState(reconnect?.account ?? '');
  const [password, setPassword] = useState('');
  const [server, setServer] = useState('');
  const [purpose, setPurpose] = useState<Purpose>(icloud ? { ...DEFAULT_PURPOSE, mail: true } : DEFAULT_PURPOSE);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [note, setNote] = useState('');
  const refused = useRefusedField(SIGN_IN_FIELDS);
  const idPrefix = reconnect ? `re-${provider}` : provider;

  const submit = async () => {
    const asked = reconnect ? purposeOf(reconnect) : purpose;
    if (email.trim() === '' || password === '') {
      setMessage(icloud ? 'Enter your Apple Account email and the app-specific password.' : 'Enter the address and the password.');
      return;
    }
    if (purposeEmpty(asked)) {
      setMessage('Choose at least one thing to set up.');
      return;
    }
    setBusy(true);
    setMessage('');
    setNote('');
    try {
      const answer = await useConnectorsStore.getState().signIn(provider, { email: email.trim(), password, ...(server.trim() ? { server: server.trim() } : {}) }, asked);
      setPassword('');
      toastSuccess(reconnect ? 'Signed in again' : `${answer.connector.label || (icloud ? 'iCloud' : 'The server')} is connected`);
      refused.clear();
      setNote(flowProblem(answer.error) || (reconnect ? 'Signed in again. Syncing resumes.' : 'Connected. The first check is running.'));
    } catch (error) {
      setMessage(refused.fail(error, 'The sign-in did not work.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  const body = (
    <form
      className="flex flex-col gap-3.5"
      aria-label={icloud ? 'Connect iCloud' : 'Connect a calendar server'}
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      {reconnect ? null : icloud ? (
        <>
          <Step n={1}>At <b className="font-semibold text-[var(--ink)]">account.apple.com</b>, open Sign-In and Security, then App-Specific Passwords.</Step>
          <Step n={2}>Make one called “Harbour” and paste it below.</Step>
        </>
      ) : (
        <Step n={1}>Use the address and password you use for the server. Harbour finds the calendar and contacts address from the email.</Step>
      )}
      <Input {...refused.mark('email')} error={refused.said('email')} id={`${idPrefix}-email`} label={icloud ? 'Apple Account email' : 'Email address'} type="email" autoComplete="off" placeholder={icloud ? 'name@icloud.com' : 'name@example.com'} value={email} onChange={(event) => setEmail(event.target.value)} />
      <Input {...refused.mark('appPassword', 'password')} error={refused.said('appPassword', 'password')} id={`${idPrefix}-password`} label={icloud ? 'App-specific password' : 'Password'} type="password" autoComplete="off" placeholder={icloud ? 'xxxx-xxxx-xxxx-xxxx' : ''} value={password} onChange={(event) => setPassword(event.target.value)} />
      {icloud || reconnect ? null : <Input {...refused.mark('server')} error={refused.said('server')} id={`${idPrefix}-server`} label="Server address (only if Harbour cannot find it)" type="url" placeholder="https://dav.example.com" value={server} onChange={(event) => setServer(event.target.value)} />}
      {reconnect ? null : <PurposePicker value={purpose} onChange={setPurpose} mailLabel={icloud ? 'Also add my iCloud mail (with the same app password)' : 'Mail, from the settings found for the address'} />}
      <button type="submit" className={PRIMARY_BUTTON} disabled={busy}>
        <LineIcon name="copylink" size={18} />
        {busy ? 'Connecting…' : reconnect ? 'Sign in again' : 'Connect'}
      </button>
      {message ? <p role="alert" className="text-[13.5px]">{message}</p> : null}
      {note ? <p role="status" data-testid="connect-done" className="text-[13.5px] text-[var(--ink-2)]">{note}</p> : null}
    </form>
  );
  if (bare) return <div data-testid={`connect-${provider}`}>{body}</div>;
  return icloud ? (
    <ConnectShell id="icloud" icon="cloud" name="iCloud" sub="Apple Account with two-factor sign-in" way="App password" note={{ title: 'No admin setup', text: 'iCloud speaks CalDAV and CardDAV itself. Revoking the app password at Apple disconnects Harbour without changing your Apple password.' }}>
      {body}
    </ConnectShell>
  ) : (
    <ConnectShell id="caldav" icon="server" name="Another calendar server" sub="Fastmail and any CalDAV and CardDAV server" way="Password" note={{ title: 'No admin setup', text: 'Harbour looks the server up from the email address, and asks for its address only when it cannot find it.' }}>
      {body}
    </ConnectShell>
  );
}
