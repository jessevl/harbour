/**
 * @file AliasesField.tsx
 * @description "Addresses you send from" for one mail account: the account's own address, the aliases the person added (address, the name that shows, an own signature if wanted) and, for a JMAP account such as Fastmail, the provider's own identities listed as they are. Harbour cannot test an alias without sending a mail, so the field says that the provider must allow it and that a refusal shows when the first mail goes. Changes save at once (the server checks the addresses); the compose From picker lists every address.
 * Used by: Settings › Mail accounts, one per account.
 */
import { lazy, Suspense, useEffect, useState } from 'react';
import { Input } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { listIdentities } from '@/api/mailApi';
import type { MailAccount, MailAlias } from '@/api/mailTypes';
import { looksLikeAddress } from '@/lib/mailAccounts';
import { aliasSignatureNote } from '@/lib/signatureCue';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';

const SignatureEditor = lazy(() => import('@/ui/rich/SignatureEditor').then((m) => ({ default: m.SignatureEditor })));

const ICON_BTN = 'inline-flex size-8 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--paper-2)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

const FIELDS = { aliases: 'Check the address: it needs to be a full email address that is not already listed.' };

export function AliasesField({ account }: { account: MailAccount }) {
  const refused = useRefusedField(FIELDS, { focus: false });
  const [address, setAddress] = useState('');
  const [name, setName] = useState('');
  const [problem, setProblem] = useState('');
  const [provider, setProvider] = useState<MailAlias[]>([]);

  useEffect(() => {
    if (account.protocol !== 'jmap') return;
    let live = true;
    listIdentities(account.id).then(
      (list) => live && setProvider(list.filter((p) => !account.aliases.some((a) => a.address === p.address))),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [account.id, account.protocol, account.aliases]);

  const save = async (next: MailAlias[]): Promise<boolean> => {
    const failed = await useMailAccountsStore.getState().saveAliases(account.id, next);
    if (failed) {
      setProblem(refused.fail(failed.cause, 'The addresses could not be saved. Try again in a moment.') ?? '');
      return false;
    }
    refused.clear();
    setProblem('');
    return true;
  };

  const add = async () => {
    const next = { address: address.trim(), name: name.trim(), signature: '', signatureHtml: '' };
    if (!looksLikeAddress(next.address)) {
      setProblem('Type the whole address, like shop@example.org.');
      return;
    }
    if (await save([...account.aliases, next])) {
      setAddress('');
      setName('');
    }
  };

  const change = (index: number, patch: Partial<MailAlias>): Promise<unknown> => {
    const next = account.aliases.map((a, i) => (i === index ? { ...a, ...patch } : a));
    return JSON.stringify(next) !== JSON.stringify(account.aliases) ? save(next) : Promise.resolve();
  };

  return (
    <section className="space-y-2" aria-label={`Addresses you send from with ${account.address}`}>
      <ul className="divide-y divide-[var(--line)] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)]" data-testid="alias-list">
        <li className="flex items-center gap-2 px-3 py-2 text-[13px] text-[var(--ink)]">
          <span className="min-w-0 flex-1 truncate">{account.address}</span>
          <span className="text-xs text-[var(--ink-2)]">Main</span>
        </li>
        {account.aliases.map((a, i) => (
          <li key={a.address} className="space-y-2 px-3 py-2" data-testid="alias">
            <div className="flex items-center gap-2 text-[13px] text-[var(--ink)]">
              <span className="min-w-0 flex-1 truncate">{a.address}</span>
              <button type="button" className={ICON_BTN} aria-label={`Remove ${a.address}`} onClick={() => void save(account.aliases.filter((_, j) => j !== i))}>
                <LineIcon name="trash" size={15} />
              </button>
            </div>
            <Input label="Name that shows" defaultValue={a.name} placeholder={account.name || 'Your name'} onBlur={(event) => void change(i, { name: event.target.value.trim() })} />
            <div className="space-y-1">
              <span className="text-[12.5px] font-medium text-[var(--ink)]">Own signature (optional)</span>
              <div className="rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-3 focus-within:ring-2 focus-within:ring-[var(--coral-line)]">
                <Suspense fallback={<p className="py-3 text-[13px] text-[var(--ink-2)]">Loading the editor…</p>}>
                  <SignatureEditor initialHtml={a.signatureHtml || a.signature} label={`Signature of ${a.address}`} onCommit={(html, text) => change(i, { signature: text, signatureHtml: html })} />
                </Suspense>
              </div>
              <p className="text-[12.5px] text-[var(--ink-2)]" data-testid="alias-signature-note">
                {aliasSignatureNote(account, a)}
              </p>
            </div>
          </li>
        ))}
        {provider.map((p) => (
          <li key={p.address} className="flex items-center gap-2 px-3 py-2 text-[13px] text-[var(--ink)]">
            <span className="min-w-0 flex-1 truncate">{p.address}</span>
            <span className="text-xs text-[var(--ink-2)]">From your provider</span>
          </li>
        ))}
      </ul>
      <form
        noValidate
        className="flex flex-wrap items-end gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          void add();
        }}
      >
        <div className="min-w-48 flex-1">
          <Input {...refused.mark('aliases')} label="Add an address" type="email" autoComplete="off" value={address} onChange={(event) => setAddress(event.target.value)} placeholder="shop@example.org" />
        </div>
        <div className="min-w-40 flex-1">
          <Input label="Name that shows" value={name} onChange={(event) => setName(event.target.value)} placeholder={account.name || 'Your name'} />
        </div>
        <button type="submit" className="h-10 rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Add
        </button>
      </form>
      <RefusedNote text={refused.said('aliases')} live />
      {problem ? (
        <p role="status" className="text-[12.5px] text-[var(--ink-2)]">
          {problem}
        </p>
      ) : null}
      <p className="text-xs text-[var(--ink-2)]">Your provider must allow sending from it; if not, the first mail is refused.</p>
    </section>
  );
}
