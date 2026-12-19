/**
 * @file AddMailAccount.tsx
 * @description Adding a mail account in two steps: the address, then what Harbour found for it (the provider's own words, IMAP or JMAP, the user name) and the password. The server tests the sign-in before anything is saved, and a failure says which step failed and why in plain words (nothing was kept, including the password). When nothing answers for the domain the server details are asked for as the last resort; Gmail says it comes later. An admin can make it the Home mailbox the adults share.
 * Used by: Settings › Mail accounts.
 */
import { useState } from 'react';
import { Input, Select, toastSuccess } from '@frameer/components';
import type { Discovered } from '@/api/mailTypes';
import { failureWords, foundWords, looksLikeAddress } from '@/lib/mailAccounts';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useRefusedField } from '@/ui/useRefusedField';

const BTN = 'h-9 rounded-full px-4 text-[13.5px] font-semibold outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
const PRIMARY = `${BTN} bg-[var(--coral-strong)] text-white hover:opacity-90`;
const QUIET = `${BTN} border border-[var(--line-2)] text-[var(--ink)] hover:bg-[var(--paper-2)]`;

type Step = { kind: 'address' } | { kind: 'found'; found: Discovered } | { kind: 'manual' };

/** What a refused field means (POST /api/mail/discover and /api/mail/accounts name it). */
const ACCOUNT_FIELDS = {
  address: 'Enter the whole address, such as you@example.org.',
  name: 'Keep the name under 100 characters.',
  password: 'Enter the password of this mail account.',
  'imap.host': 'Enter the IMAP server, such as imap.example.org.',
  'imap.port': 'Enter the port, a number such as 993.',
  'smtp.host': 'Enter the SMTP server, such as smtp.example.org.',
  'smtp.port': 'Enter the port, a number such as 465.',
};

const SECURITY = [
  { value: 'tls', label: 'Encrypted (TLS)' },
  { value: 'starttls', label: 'STARTTLS' },
];

export function AddMailAccount({ admin, onClose }: { admin: boolean; onClose: () => void }) {
  const [address, setAddress] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [home, setHome] = useState(false);
  const [step, setStep] = useState<Step>({ kind: 'address' });
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [imap, setImap] = useState({ host: '', port: '993', security: 'tls' });
  const [smtp, setSmtp] = useState({ host: '', port: '465', security: 'tls' });
  const refused = useRefusedField(ACCOUNT_FIELDS);

  const find = async () => {
    setBusy(true);
    setMessage('');
    const { found, cause } = await useMailAccountsStore.getState().find(address.trim());
    setBusy(false);
    refused.clear();
    if (found) setStep({ kind: 'found', found });
    else if (cause !== undefined) setMessage(refused.fail(cause, 'The settings could not be looked up.') ?? '');
    else setStep({ kind: 'manual' });
  };

  const add = async () => {
    setBusy(true);
    setMessage('');
    const manual = step.kind === 'manual';
    const result = await useMailAccountsStore.getState().add({
      address: address.trim(),
      name: name.trim() || address.trim().split('@')[0] || address.trim(),
      password,
      home,
      ...(manual ? { imap: { host: imap.host.trim(), port: Number(imap.port), security: imap.security }, smtp: { host: smtp.host.trim(), port: Number(smtp.port), security: smtp.security } } : {}),
    });
    setBusy(false);
    setPassword('');
    if (result.account) {
      toastSuccess(`${result.account.address} is added. Harbour is indexing it now.`);
      onClose();
      return;
    }
    if (result.failure) {
      refused.clear();
      setMessage(failureWords(result.failure));
    } else setMessage(refused.fail(result.cause, 'The account could not be added.') ?? '');
  };

  const canFind = looksLikeAddress(address) && !busy;
  const canAdd = !busy && password !== '' && (step.kind === 'found' || (step.kind === 'manual' && imap.host.trim() !== '' && smtp.host.trim() !== ''));

  return (
    <form
      aria-label="Add a mail account"
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        if (step.kind === 'address') void find();
        else if (canAdd) void add();
      }}
    >
      <Input {...refused.mark('address')} error={refused.said('address')} label="Email address" type="email" autoComplete="off" value={address} onChange={(event) => { setAddress(event.target.value); if (step.kind !== 'address') setStep({ kind: 'address' }); }} placeholder="you@example.org" />
      {step.kind === 'found' ? (
        <p role="status" data-testid="found-settings" className="rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3 text-[13.5px] leading-[1.5] text-[var(--ink)]">
          Found the settings: <b>{foundWords(step.found)}</b>
          {step.found.username ? <> · user name {step.found.username}</> : null}.{step.found.note ? ` ${step.found.note}` : ''} Enter the password and Harbour tests the sign-in before it saves anything.
        </p>
      ) : null}
      {step.kind === 'manual' ? (
        <div className="space-y-3">
          <p role="status" className="text-[13.5px] text-[var(--ink-2)]">Nothing answered for that domain, so Harbour needs the server details. These are the last resort.</p>
          <div className="grid grid-cols-[1fr_88px_150px] items-end gap-2">
            <Input {...refused.mark('imap.host')} error={refused.said('imap.host')} label="IMAP server" value={imap.host} onChange={(event) => setImap({ ...imap, host: event.target.value })} />
            <Input {...refused.mark('imap.port')} error={refused.said('imap.port')} label="Port" inputMode="numeric" value={imap.port} onChange={(event) => setImap({ ...imap, port: event.target.value })} />
            <Select aria-label="IMAP security" fullWidth value={imap.security} onChange={(value) => setImap({ ...imap, security: value })} options={SECURITY} />
            <Input {...refused.mark('smtp.host')} error={refused.said('smtp.host')} label="SMTP server" value={smtp.host} onChange={(event) => setSmtp({ ...smtp, host: event.target.value })} />
            <Input {...refused.mark('smtp.port')} error={refused.said('smtp.port')} label="Port" inputMode="numeric" value={smtp.port} onChange={(event) => setSmtp({ ...smtp, port: event.target.value })} />
            <Select aria-label="SMTP security" fullWidth value={smtp.security} onChange={(value) => setSmtp({ ...smtp, security: value })} options={SECURITY} />
          </div>
        </div>
      ) : null}
      {step.kind !== 'address' ? (
        <>
          <Input {...refused.mark('name')} error={refused.said('name')} label="Name on your mail" value={name} onChange={(event) => setName(event.target.value)} placeholder="Jelle" />
          <Input {...refused.mark('password')} error={refused.said('password')} label="Password" type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} />
          {admin ? (
            <label className="flex items-center gap-2 text-[13.5px] text-[var(--ink)]">
              <input type="checkbox" checked={home} onChange={(event) => setHome(event.target.checked)} />
              This is the Home mailbox, shared by the adults
            </label>
          ) : null}
        </>
      ) : null}
      {message ? (
        <p role="alert" data-testid="account-problem" className="text-[13.5px] text-[var(--ink)]">
          {message}
        </p>
      ) : null}
      <div className="flex justify-end gap-2">
        <button type="button" className={QUIET} onClick={onClose}>
          Cancel
        </button>
        {step.kind === 'address' ? (
          <button type="submit" disabled={!canFind} className={PRIMARY}>
            {busy ? 'Looking…' : 'Find the settings'}
          </button>
        ) : (
          <button type="submit" disabled={!canAdd} className={PRIMARY}>
            {busy ? 'Signing in…' : 'Add account'}
          </button>
        )}
      </div>
    </form>
  );
}
