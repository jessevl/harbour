/**
 * @file ConnectorsSettings.tsx
 * @description Settings › Connected accounts: your connections as rows (the provider's icon, the account, its state on the right); a row opens the connection's panel in place (ConnectedAccountPanel: Reconnect when the provider refused it, what Harbour may do, what the family sees, Copy in Harbour, Check now, Move into Harbour, Disconnect). Then one row for each way in, opening its card in place (Microsoft's device code, Google's browser sign-in, iCloud and any other CalDAV/CardDAV server with a password), and the household's apps (ClientIdsForm). Google returns the browser here with `?flow=<id>`, and the page says how that ended; `?connection=<id>` opens that connection. Kids and helpers get a 403 from the server and one line here.
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { getFlow } from '@/api/connectorsApi';
import type { Flow } from '@/api/connectorsTypes';
import { flowProblem, stateOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useMePerson } from '@/stores/mePerson';
import { GoogleConnect } from '@/ui/connect/GoogleConnect';
import { MicrosoftConnect } from '@/ui/connect/MicrosoftConnect';
import { PasswordConnect } from '@/ui/connect/PasswordConnect';
import { Group, Note, Row } from '@frameer/settings';
import { ClientIdsForm } from './ClientIdsForm';
import { ConnectedAccountPanel } from './ConnectedAccountPanel';
import { providerLine } from './settingsHelpers';

/** What the page says about the sign-in Google just sent the browser back from. */
function returnWords(flow: Flow | null, expired: boolean): string {
  if (expired) return 'That sign-in link ran out or was already used. Start again.';
  if (!flow) return '';
  switch (flow.state) {
    case 'done':
      return flowProblem(flow.error) || 'Google is connected. The first check is running.';
    case 'denied':
      return 'Google said no. Nothing was connected.';
    case 'expired':
      return 'The sign-in ran out. Start again.';
    default:
      return 'The sign-in could not be finished. Start again.';
  }
}

export function ConnectorsSettings() {
  const me = useMePerson();
  const { connectors, loaded, forbidden, failed, apps } = useConnectorsStore();
  // Google sends the browser back with ?flow=<id> (or ?error=expired), and an older link names a connection with ?connection=<id>: read them once, then clean the address.
  const [back] = useState(() => {
    const query = new URLSearchParams(window.location.search);
    return { flow: query.get('flow') ?? '', expired: query.get('error') === 'expired', connection: query.get('connection') ?? '' };
  });
  const [returned, setReturned] = useState(back.expired ? returnWords(null, true) : '');
  const [opened, setOpened] = useState(back.connection);

  useEffect(() => useConnectorsStore.getState().start(), []);
  useEffect(() => {
    if (back.flow === '' && !back.expired && back.connection === '') return;
    window.history.replaceState(null, '', window.location.pathname);
    if (back.flow) void getFlow(back.flow).then((flow) => setReturned(returnWords(flow, false))).catch(() => undefined);
  }, [back.flow, back.expired, back.connection]);

  if (forbidden) return <Note role="status" testId="connectors-forbidden">Connecting accounts is for the household&rsquo;s adults.</Note>;
  const mine = connectors.filter((c) => c.user === me?.id && c.provider !== 'ics' && c.full);
  const who = me?.name ?? 'you';
  return (
    <div className="space-y-6" data-testid="connectors-settings">
      {returned ? (
        <p role="status" data-testid="connect-return" className="rounded-2xl bg-[var(--paper-2)] px-3.5 py-3 text-[13.5px]">
          {returned}
        </p>
      ) : null}

      <Group title="Your connections" label="Connections">
        {mine.map((connector) => (
          <Row key={connector.id} line={providerLine(connector)} label={connector.label} hint={connector.account} value={stateOf(connector).words} testId="connection" open={opened === connector.id} onOpenChange={(on) => setOpened(on ? connector.id : '')}>
            <ConnectedAccountPanel connector={connector} owner={me ?? undefined} mine admin={me?.admin === true} onGone={() => setOpened('')} />
          </Row>
        ))}
        {!loaded && !failed ? <Row label="Loading…" /> : null}
        {loaded && mine.length === 0 && !failed ? <Row line="plug" label="No connected account yet" /> : null}
      </Group>
      {failed ? <Note role="alert">The connections could not be loaded. Try again in a moment.</Note> : null}

      <Group title="Connect" label="Connect an account" foot="Calendars and contacts sync both ways, every few minutes.">
        <Row line="ms" label="Microsoft" hint="Outlook.com, Microsoft 365">
          <MicrosoftConnect appSet={apps?.microsoft.set === true} who={who} bare />
        </Row>
        <Row line="goog" label="Google" hint="Calendar and contacts">
          <GoogleConnect ready={apps?.google.set === true && apps.returnUrl !== ''} bare />
        </Row>
        <Row line="cloud" label="iCloud" hint="With an app-specific password">
          <PasswordConnect provider="icloud" bare />
        </Row>
        <Row line="server" label="Another server" hint="CalDAV and CardDAV">
          <PasswordConnect provider="caldav" bare />
        </Row>
      </Group>

      <ClientIdsForm admin={me?.admin === true} />
    </div>
  );
}
