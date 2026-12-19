/**
 * @file MicrosoftConnect.tsx
 * @description The Microsoft card of Connect: choose what to set up, start the device code, show the code and the address, and follow the sign-in until it is done, expired, denied or failed (the server polls Microsoft, so closing the page does not stop it). Without a client ID the card says who to ask. For a Reconnect it skips the choice and asks for what the connection already does.
 * Used by: Settings › Connectors and the connected account panel.
 */
import { useEffect, useState } from 'react';
import { toastSuccess } from '@frameer/components';
import type { Connector, Flow, Purpose } from '@/api/connectorsTypes';
import { DEFAULT_PURPOSE, flowProblem, purposeEmpty, purposeOf } from '@/lib/connectors';
import { requestErrorMessage } from '@/stores/authStore';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { ConnectShell, Step } from './ConnectShell';
import { PRIMARY_BUTTON, QUIET_BUTTON } from './buttons';
import { DeviceCode } from './DeviceCode';
import { PurposePicker } from './PurposePicker';

const ENDINGS: Partial<Record<Flow['state'], string>> = {
  expired: 'The code ran out. Start again for a new one.',
  denied: 'Microsoft said no. Nothing was connected.',
  failed: 'The sign-in could not be finished. Start again.',
};

export function MicrosoftConnect({ appSet, who, reconnect, bare }: { appSet: boolean; who: string; reconnect?: Connector; bare?: boolean }) {
  const flow = useConnectorsStore((s) => (s.flow?.provider === 'microsoft' ? s.flow : null));
  const [purpose, setPurpose] = useState<Purpose>(DEFAULT_PURPOSE);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [finished, setFinished] = useState<Flow | null>(null);

  useEffect(() => () => useConnectorsStore.getState().unfollow(), []);

  const start = async () => {
    const asked = reconnect ? purposeOf(reconnect) : purpose;
    if (purposeEmpty(asked)) {
      setMessage('Choose at least one thing to set up.');
      return;
    }
    setBusy(true);
    setMessage('');
    setFinished(null);
    try {
      const store = useConnectorsStore.getState();
      const first = await store.startMicrosoft(asked);
      const last = await store.follow(first);
      await store.cancelFlow();
      setFinished(last);
      if (last.state === 'done') toastSuccess(reconnect ? 'Signed in again' : 'Microsoft is connected');
    } catch (error) {
      setMessage(requestErrorMessage(error, 'The sign-in could not be started.'));
      useConnectorsStore.getState().unfollow();
    } finally {
      setBusy(false);
    }
  };

  const stop = () => {
    void useConnectorsStore.getState().cancelFlow();
    setBusy(false);
  };

  const body = (
    <>
      {flow && flow.state === 'pending' ? (
        <>
          <DeviceCode flow={flow} who={who} />
          <button type="button" className={`${QUIET_BUTTON} self-start`} onClick={stop}>Cancel</button>
        </>
      ) : finished?.state === 'done' ? (
        <div role="status" data-testid="connect-done" className="space-y-1 text-[13.5px]">
          <p className="font-medium">{reconnect ? 'Signed in again. Syncing resumes.' : 'Connected. The first check is running.'}</p>
          {flowProblem(finished.error) ? <p className="text-[var(--ink-2)]">{flowProblem(finished.error)}</p> : null}
        </div>
      ) : !appSet ? (
        <p role="status" className="text-[13.5px] text-[var(--ink-2)]">Ask your admin to add Microsoft under Connectors, in the Admin, once section below.</p>
      ) : (
        <>
          {reconnect ? null : (
            <>
              <Step n={1}>Choose what Harbour sets up for {who}.</Step>
              <PurposePicker value={purpose} onChange={setPurpose} mailLabel="Mail, through the same sign-in (Outlook.com, Hotmail, Microsoft 365)" />
            </>
          )}
          <button type="button" className={PRIMARY_BUTTON} disabled={busy} onClick={() => void start()}>
            {reconnect ? 'Reconnect with Microsoft' : 'Get a sign-in code'}
          </button>
        </>
      )}
      {finished && finished.state !== 'done' && ENDINGS[finished.state] ? <p role="status" className="text-[13.5px] text-[var(--ink-2)]">{ENDINGS[finished.state]}</p> : null}
      {message ? <p role="alert" className="text-[13.5px] ">{message}</p> : null}
    </>
  );
  if (bare) return <div className="flex flex-col gap-3.5" data-testid="connect-microsoft">{body}</div>;
  return (
    <ConnectShell id="microsoft" icon="ms" name="Microsoft" sub="Outlook.com, Hotmail, Microsoft 365" way="Code on any device" note={{ title: 'Admin, once', text: 'Register Harbour in Microsoft Entra for personal and work accounts, and allow public client flows. Paste the client ID under Settings › Connectors.' }}>
      {body}
    </ConnectShell>
  );
}
