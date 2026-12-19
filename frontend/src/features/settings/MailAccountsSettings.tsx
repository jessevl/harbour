/**
 * @file MailAccountsSettings.tsx
 * @description Settings › Mail accounts: the accounts Harbour reads and sends through (yours, and the Home mailbox the adults share) as rows with the state in words on the right ("Indexing 4,200 of 18,311", "Up to date", "The password was refused"). A row opens in place: Check now and Remove (which asks in place and changes nothing at the provider), then the signature for new mail and the addresses you send from, each a row that opens its editor in place. Add an account is the last row and opens its two steps in place (AddMailAccount). Under "This browser": Mail links (Harbour as the browser's mailto: handler) and Mail on this device. Under the accounts, a line says when Compass, the household's AI, reads mail and for what (CompassHouseholdNote). Kids and helpers have no mail; the server answers them 403 and the page says so in one line.
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { toastSuccess } from '@frameer/components';
import type { MailAccount } from '@/api/mailTypes';
import { accountLine, stateWords } from '@/lib/mailAccounts';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMePerson } from '@/stores/mePerson';
import { Group, Note, Row } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { AddMailAccount } from './AddMailAccount';
import { AliasesField } from './AliasesField';
import { CompassHouseholdNote } from './CompassHouseholdNote';
import { DeviceMailCard } from './DeviceMailCard';
import { MailLinksCard } from './MailLinksCard';
import { SignatureField } from './SignatureField';

function AccountRow({ account }: { account: MailAccount }) {
  const [confirming, setConfirming] = useState(false);
  const store = useMailAccountsStore.getState;
  const aliases = account.aliases.length;
  return (
    <Row
      line={account.home ? 'home' : 'mail'}
      label={account.home ? 'Home mailbox' : account.name || account.address}
      hint={`${account.address} · ${accountLine({ home: account.home, protocol: account.protocol, state: 'ok' })}`}
      value={stateWords(account)}
      name={account.address}
      testId="mail-account"
    >
      <div className="flex flex-wrap gap-2">
        <button type="button" className={ROW_BUTTON} aria-label={`Check now, ${account.address}`} onClick={() => void store().syncNow(account.id)}>
          Check now
        </button>
        <button type="button" className={ROW_BUTTON} aria-label={`Remove ${account.address}`} onClick={() => setConfirming(true)}>
          Remove
        </button>
      </div>
      {confirming ? (
        <div role="group" aria-label={`Remove ${account.address}`} className="flex flex-wrap items-center gap-2 rounded-xl bg-[var(--paper-2)] px-3 py-2 text-[13px] text-[var(--ink)]">
          <span className="flex-1">Harbour forgets it and its index. Nothing changes at your provider.</span>
          <button type="button" className={ROW_BUTTON} onClick={() => setConfirming(false)}>
            Keep it
          </button>
          <button type="button" className={SAVE_BUTTON} onClick={() => void store().remove(account).then((done) => done && toastSuccess(`${account.address} was removed.`))}>
            Remove
          </button>
        </div>
      ) : null}
      <div className="-mx-3.5 divide-y divide-[var(--line)] border-t border-[var(--line)] max-sm:mx-0">
        <Row line="rename" label="Signature" value={account.signatureHtml || account.signature ? 'Set' : 'None'}>
          <SignatureField account={account} />
        </Row>
        <Row line="send" label="Addresses you send from" value={aliases === 0 ? 'Only this one' : `${aliases + 1} addresses`}>
          <AliasesField account={account} />
        </Row>
      </div>
    </Row>
  );
}

export function MailAccountsSettings() {
  const me = useMePerson();
  const { accounts, loaded, forbidden, failed } = useMailAccountsStore();
  const [adding, setAdding] = useState(false);

  useEffect(() => useMailAccountsStore.getState().start(), []);

  if (forbidden) return <Note role="status" testId="mail-forbidden-settings">Mail is for the household&rsquo;s adults.</Note>;
  return (
    <div className="space-y-6" data-testid="mail-accounts-settings">
      <Group title="Accounts" label="Mail accounts" foot="Your provider keeps the mail; Harbour keeps an index.">
        {accounts.map((account) => (
          <AccountRow key={account.id} account={account} />
        ))}
        {!loaded && !failed ? <Row label="Loading…" /> : null}
        <Row line="plus" label="Add an account" open={adding} onOpenChange={setAdding}>
          <AddMailAccount admin={me?.admin === true} onClose={() => setAdding(false)} />
        </Row>
      </Group>
      {failed ? <Note role="alert">The accounts could not be loaded. Try again in a moment.</Note> : null}
      <CompassHouseholdNote />
      <Group title="This browser">
        <MailLinksCard />
        <DeviceMailCard />
      </Group>
    </div>
  );
}
