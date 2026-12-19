/**
 * @file Reconnect.tsx
 * @description Signing in again to a connection that was revoked: the provider's own sign-in without the choice of what to set up (the connection already knows), so the same account is reused and its state goes back to ok. Signing in to the same account is the Reconnect of docs/api/connectors.md.
 * Used by: Settings › Connectors and the connected account panel.
 */
import type { Connector } from '@/api/connectorsTypes';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { GoogleConnect } from './GoogleConnect';
import { MicrosoftConnect } from './MicrosoftConnect';
import { PasswordConnect } from './PasswordConnect';

export function Reconnect({ connector, who }: { connector: Connector; who: string }) {
  const apps = useConnectorsStore((s) => s.apps);
  switch (connector.provider) {
    case 'microsoft':
      return <MicrosoftConnect bare appSet={apps?.microsoft.set === true} who={who} reconnect={connector} />;
    case 'google':
      return <GoogleConnect bare ready={apps?.google.set === true} reconnect={connector} />;
    case 'icloud':
    case 'caldav':
      return <PasswordConnect bare provider={connector.provider} reconnect={connector} />;
    default:
      return null;
  }
}
