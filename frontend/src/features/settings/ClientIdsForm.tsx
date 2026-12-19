/**
 * @file ClientIdsForm.tsx
 * @description The household's apps on Settings › Connected accounts: two rows, Microsoft and Google, with whether each is set on the row; a row opens the client ID (and for Google the secret and the return address Google needs in its console). Admins save and remove them (Remove asks first and says what it disconnects: every connection made with that app goes to Reconnect); other adults see whether each is set. The Google secret is write-only: the server never sends it back, so the field is empty and says "Saved" when one is stored.
 * Used by: Settings › Connected accounts.
 */
import { useState } from 'react';
import { Input, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { AppSettings } from '@/api/connectorsTypes';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useRefusedField } from '@/ui/useRefusedField';
import { PRIMARY_BUTTON, QUIET_BUTTON } from '@/ui/connect/buttons';
import { Group, Row } from '@frameer/settings';

/** What a refused client ID means (PUT /api/connectors/apps names it). */
const APP_FIELDS = {
  'microsoft.clientId': 'Paste the Application (client) ID from Azure: 32 letters and digits in five groups, such as 00000000-0000-0000-0000-000000000000.',
  'google.clientId': 'Paste the whole client ID from Google; it ends in .apps.googleusercontent.com.',
};

export function ClientIdsForm({ admin }: { admin: boolean }) {
  const apps = useConnectorsStore((s) => s.apps);
  if (!apps) return null;
  return <ClientIds admin={admin} apps={apps} />;
}

/** The form, mounted once the apps are known so its fields start from what is stored. */
function ClientIds({ admin, apps }: { admin: boolean; apps: AppSettings }) {
  const [microsoft, setMicrosoft] = useState(apps.microsoft.clientId);
  const [google, setGoogle] = useState(apps.google.clientId);
  const [secret, setSecret] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(APP_FIELDS);

  const connectors = useConnectorsStore((s) => s.connectors);

  /** Remove can only be undone by typing the ID again, and it cuts every connection made with the app: it asks first. */
  const askRemove = (which: 'microsoft' | 'google') => {
    const name = which === 'microsoft' ? 'Microsoft' : 'Google';
    const count = connectors.filter((c) => c.provider === which).length;
    const cut = count === 0 ? `No one is connected with ${name} now; nobody can connect it until a client ID is saved again.` : `${count === 1 ? 'The household’s one' : `All ${count} of the household’s`} ${name} ${count === 1 ? 'connection stops' : 'connections stop'} syncing and ${count === 1 ? 'needs' : 'need'} Reconnect once a client ID is saved again.`;
    useConfirmStore.getState().requestConfirm({
      title: `Remove the ${name} client ID?`,
      message: cut,
      confirmLabel: 'Remove',
      variant: 'danger',
      onConfirm: () => void save(which, true),
    });
  };

  const save = async (which: 'microsoft' | 'google', remove = false) => {
    setBusy(true);
    setMessage('');
    refused.clear();
    try {
      if (which === 'microsoft') await useConnectorsStore.getState().saveApps({ microsoft: remove ? null : { clientId: microsoft.trim() } });
      else await useConnectorsStore.getState().saveApps({ google: remove ? null : { clientId: google.trim(), ...(secret ? { clientSecret: secret } : {}) } });
      if (which === 'google') setSecret('');
      toastSuccess(remove ? `${which === 'microsoft' ? 'Microsoft' : 'Google'} removed` : `${which === 'microsoft' ? 'Microsoft' : 'Google'} saved`);
    } catch (error) {
      setMessage(refused.fail(error, 'Could not save that.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Group title="Household apps" label="Admin, once" testId="client-ids" foot={admin ? 'Your own Microsoft and Google apps, so no company sees your sign-ins.' : 'Only the household’s admins change these.'}>
      {message ? <p role="alert" className="px-3.5 py-2 text-[13.5px]">{message}</p> : null}
      <Row line="ms" label="Microsoft" value={apps.microsoft.set ? 'Set' : 'Not set'}>
        <form
          className="space-y-3"
          aria-label="Microsoft client ID"
          onSubmit={(event) => {
            event.preventDefault();
            void save('microsoft');
          }}
        >
          <Input {...refused.mark('microsoft.clientId')} error={refused.said('microsoft.clientId')} id="ms-client-id" label="Application (client) ID" value={microsoft} readOnly={!admin} placeholder="00000000-0000-0000-0000-000000000000" onChange={(event) => setMicrosoft(event.target.value)} />
          {admin ? (
            <div className="flex gap-2">
              <button type="submit" className={PRIMARY_BUTTON} disabled={busy || microsoft.trim() === ''}>Save Microsoft</button>
              {apps.microsoft.set ? <button type="button" className={QUIET_BUTTON} disabled={busy} onClick={() => askRemove('microsoft')}>Remove</button> : null}
            </div>
          ) : null}
        </form>
      </Row>
      <Row line="goog" label="Google" value={apps.google.set ? 'Set' : 'Not set'}>
        <form
          className="space-y-3"
          aria-label="Google client"
          onSubmit={(event) => {
            event.preventDefault();
            void save('google');
          }}
        >
          <Input {...refused.mark('google.clientId')} error={refused.said('google.clientId')} id="google-client-id" label="Client ID" value={google} readOnly={!admin} placeholder="….apps.googleusercontent.com" onChange={(event) => setGoogle(event.target.value)} />
          {admin ? <Input id="google-client-secret" label="Client secret" type="password" autoComplete="off" value={secret} placeholder={apps.google.set ? 'Saved. Type a new one to replace it.' : ''} onChange={(event) => setSecret(event.target.value)} /> : null}
          <p className="text-[13px] text-[var(--ink-2)]">
            Return address: <code className="break-all font-mono text-[12.5px] text-[var(--ink)]">{apps.returnUrl || 'set HARBOUR_PUBLIC_URL on the server first'}</code>
          </p>
          {admin ? (
            <div className="flex gap-2">
              <button type="submit" className={PRIMARY_BUTTON} disabled={busy || google.trim() === ''}>Save Google</button>
              {apps.google.set ? <button type="button" className={QUIET_BUTTON} disabled={busy} onClick={() => askRemove('google')}>Remove</button> : null}
            </div>
          ) : null}
        </form>
      </Row>
    </Group>
  );
}
