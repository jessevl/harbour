/**
 * @file GoogleConnect.tsx
 * @description The Google card of Connect: choose calendar and contacts (Gmail is not in this version), then sign in at Google in this browser, which Google sends back to the household's own address. Without a client ID or a public address the card says who to ask. The warning that Harbour is not verified is part of the card, since it is what the person will see.
 * Used by: Settings › Connectors and the connected account panel.
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Connector, Purpose } from '@/api/connectorsTypes';
import { DEFAULT_PURPOSE, purposeEmpty, purposeOf } from '@/lib/connectors';
import { requestErrorMessage } from '@/stores/authStore';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { ConnectShell, Step } from './ConnectShell';
import { PRIMARY_BUTTON } from './buttons';
import { PurposePicker } from './PurposePicker';

export function GoogleConnect({ ready, reconnect, bare }: { ready: boolean; reconnect?: Connector; bare?: boolean }) {
  const [purpose, setPurpose] = useState<Purpose>(DEFAULT_PURPOSE);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');

  const start = async () => {
    const asked = { ...(reconnect ? purposeOf(reconnect) : purpose), mail: false, returnTo: '/settings/connectors' };
    if (purposeEmpty(asked)) {
      setMessage('Choose at least one thing to set up.');
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const flow = await useConnectorsStore.getState().startGoogle(asked);
      if (flow.authorizeUrl) window.location.assign(flow.authorizeUrl);
      else setMessage('Google did not give a sign-in address.');
    } catch (error) {
      setMessage(requestErrorMessage(error, 'The sign-in could not be started.'));
      setBusy(false);
    }
  };

  const body = (
    <>
      {ready ? (
        <>
          {reconnect ? null : (
            <>
              <Step n={1}>Open this on a device that can reach Harbour, at home or over the VPN.</Step>
              <PurposePicker value={purpose} onChange={setPurpose} />
              <Step n={2}>Sign in with Google and allow calendar and contacts. Google sends your browser back to Harbour, and you are done.</Step>
            </>
          )}
          <button type="button" className={PRIMARY_BUTTON} disabled={busy} onClick={() => void start()}>
            <LineIcon name="goog" size={18} />
            {reconnect ? 'Reconnect with Google' : 'Sign in with Google'}
          </button>
          <div className="flex gap-2.5 rounded-[var(--radius-list)] border border-[var(--line-2)] px-3.5 py-3 text-[13px] leading-[1.45]">
            <LineIcon name="info" size={18} />
            <span>Google will warn that Harbour isn’t verified. That’s expected for your own family server: choose Advanced, then Continue.</span>
          </div>
        </>
      ) : (
        <p role="status" className="text-[13.5px] text-[var(--ink-2)]">Ask your admin to add Google under Connectors, and to set the server address (HARBOUR_PUBLIC_URL) first.</p>
      )}
      {message ? <p role="alert" className="text-[13.5px]">{message}</p> : null}
    </>
  );
  if (bare) return <div className="flex flex-col gap-3.5" data-testid="connect-google">{body}</div>;
  return (
    <ConnectShell id="google" icon="goog" name="Google" sub="Google accounts and Workspace" way="Browser sign-in" note={{ title: 'Admin, once', text: 'Create a Google Cloud project with the Calendar and People APIs and a web client whose return address is on a domain you own. Set it to In production, or Google’s sign-ins stop working after 7 days.' }}>
      {body}
    </ConnectShell>
  );
}
