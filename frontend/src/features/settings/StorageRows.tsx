/**
 * @file StorageRows.tsx
 * @description Where everyone's things live, on Settings › Storage (admins): one row per adult and kid with where their calendar, contacts and mail are on the right ("In Harbour" until they connect an account, else the provider). A row opens in place to the three, in words ("Outlook.com · Connected, two-way", "+ Work feed", "Family book only" for a kid, the mail accounts), and to each of their connections as a row that opens its panel (ConnectedAccountPanel; only its owner changes it, an admin may Disconnect). The family space is always in Harbour and keeps no mail.
 * Used by: StorageSettings.
 */
import { useEffect, useState } from 'react';
import type { Person } from '@/api';
import { listAccounts } from '@/api/mailApi';
import type { MailAccount } from '@/api/mailTypes';
import type { Connector } from '@/api/connectorsTypes';
import { accountLine } from '@/lib/mailAccounts';
import { connectedWords, connectorsOf, stateOf, workFeedsOf } from '@/lib/connectors';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { useMePerson } from '@/stores/mePerson';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { Group, Row } from '@frameer/settings';
import { ConnectedAccountPanel } from './ConnectedAccountPanel';
import { providerLine } from './settingsHelpers';

/** Where a kind of a person's data lives, in words. */
function whereWords(kind: 'calendar' | 'contacts', connectors: readonly Connector[], feeds: number): string {
  const connected = connectors.filter((c) => c.permissions[kind] !== 'none');
  const words = connected.length > 0 ? connected.map((c) => `${c.label} · ${connectedWords(c, kind)}`).join(', ') : 'In Harbour';
  return kind === 'calendar' && feeds > 0 ? `${words} + Work feed` : words;
}

function mailWords(person: Person, connectors: readonly Connector[], mine: boolean, accounts: readonly MailAccount[]): string {
  if (person.role === 'kid') return 'None';
  const own = mine ? accounts.filter((a) => !a.home) : [];
  if (own.length > 0) return own.map((a) => `${a.address} · ${accountLine(a)}`).join(', ');
  const viaConnector = connectors.find((c) => c.permissions.mail);
  if (viaConnector) return viaConnector.label;
  return mine ? 'None yet' : 'In their own account';
}

function Fact({ label, children }: { label: string; children: string }) {
  return (
    <p className="grid grid-cols-[90px_minmax(0,1fr)] gap-3 text-[13.5px]">
      <span className="text-[var(--ink-2)]">{label}</span>
      <span className="min-w-0 text-[var(--ink)]">{children}</span>
    </p>
  );
}

export function StorageRows({ people, admin }: { people: readonly Person[]; admin: boolean }) {
  const me = useMePerson();
  const { connectors } = useConnectorsStore();
  const [accounts, setAccounts] = useState<MailAccount[]>([]);
  useEffect(() => useConnectorsStore.getState().start(), []);
  useEffect(() => {
    let live = true;
    // Kids and helpers have no mail; the server answers them 403 and the line says None.
    void listAccounts()
      .then((list) => live && setAccounts(list))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, []);

  return (
    <Group title="Where things live" label="Where everything lives" testId="storage-rows">
      {people
        .filter((p) => p.role === 'adult' || p.role === 'kid')
        .map((p) => {
          const theirs = connectorsOf(connectors, p.id);
          const feeds = workFeedsOf(connectors, p.id).length;
          return (
            <Row key={p.id} lead={<PersonAvatar initial={p.initial} hue={p.hue} size={32} />} label={p.name} hint={p.role === 'kid' ? 'Kid' : p.admin ? 'Adult · admin' : 'Adult'} value={theirs.length > 0 ? theirs.map((c) => c.label).join(', ') : 'In Harbour'} name={p.name}>
              <div className="space-y-1.5">
                <Fact label="Calendar">{whereWords('calendar', theirs, feeds)}</Fact>
                <Fact label="Contacts">{p.role === 'kid' ? 'Family book only' : whereWords('contacts', theirs, 0)}</Fact>
                <Fact label="Mail">{mailWords(p, theirs, p.id === me?.id, accounts)}</Fact>
              </div>
              {theirs.length > 0 ? (
                <div className="-mx-3.5 divide-y divide-[var(--line)] border-t border-[var(--line)] max-sm:mx-0">
                  {theirs.map((c) => (
                    <Row key={c.id} line={providerLine(c)} label={c.label} hint={c.account} value={stateOf(c).words} name={`${p.name} · ${c.label}`}>
                      <ConnectedAccountPanel connector={c} owner={p} mine={c.user === me?.id} admin={admin} onGone={() => undefined} />
                    </Row>
                  ))}
                </div>
              ) : null}
            </Row>
          );
        })}
      <Row line="home" label="Family space" hint="Shared by everyone" value="Always in Harbour" />
    </Group>
  );
}
