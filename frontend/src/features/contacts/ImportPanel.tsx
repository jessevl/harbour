/**
 * @file ImportPanel.tsx
 * @description The right panel of New contact: Suggestions and Import. Suggestions says which existing cards the paste matches ("Already in Contacts"), and the people who wrote to the family in the last 90 days and are on no card (from mail: a press puts their name and address in the paste box), and offers the ways to bring people in. Import takes a vCard or CSV file with what to do with duplicates (skip, add anyway, or merge), into the book and folder chosen on the form (`POST /api/contacts/import`).
 * Used by: the New contact page.
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import { Select, toastError, toastSuccess } from '@frameer/components';
import { followImportJob, importContacts } from '@/api/contactsApi';
import type { UnknownSender } from '@/api/composeTypes';
import type { OnDuplicate } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import { refreshBook } from '@/sync/dav/contactsOperations';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';
import { Kicker } from './parts';

export type PanelTab = 'suggestions' | 'import';

export function Suggestions({ matches, senders = [], onUse, onImport }: { matches: readonly Card[]; senders?: readonly UnknownSender[]; onUse?: (sender: UnknownSender) => void; onImport: () => void }) {
  const ways = 'flex w-full items-center gap-3 px-3.5 py-3 text-left text-[13.5px] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)]';
  return (
    <div className="flex flex-col gap-3.5">
      {matches.length > 0 ? (
        <div role="status" className="rounded-[var(--radius-list)] bg-[var(--coral-soft)] px-3.5 py-3 text-[13px] text-[var(--ink)]">
          <b className="font-semibold">Already in Contacts.</b> {matches.map((c) => c.name.full).join(', ')} has the same e-mail address or number. Merging them later is under Duplicates.
        </div>
      ) : null}
      <Kicker>Wrote to the family, not in contacts</Kicker>
      {senders.length > 0 ? (
        <ul aria-label="Wrote to the family" data-testid="mail-suggestions" className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
          {senders.map((s) => (
            <li key={s.address}>
              <button type="button" onClick={() => onUse?.(s)} className={ways}>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium text-[var(--ink)]">{s.name || s.address}</span>
                  <span className="block truncate text-xs text-[var(--ink-2)]">
                    {s.name ? `${s.address} · ` : ''}
                    {s.messages} {s.messages === 1 ? 'mail' : 'mails'}
                  </span>
                </span>
                <span className="text-xs text-[var(--ink-2)]">Use</span>
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="rounded-[var(--radius-list)] border border-[var(--line)] px-3.5 py-3 text-[13px] text-[var(--ink-2)]">Nobody who wrote to the family in the last 90 days is missing from Contacts.</p>
      )}
      <Kicker>Or bring them in</Kicker>
      <ul className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
        <li>
          <button type="button" onClick={onImport} className={ways}>
            <LineIcon name="upload" size={18} />
            <span className="flex-1">Import a vCard or a CSV</span>
          </button>
        </li>
        <li>
          <AppLink href="/settings/devices" className={ways}>
            <LineIcon name="smartphone" size={18} />
            <span className="flex-1">From your phone’s contacts</span>
          </AppLink>
        </li>
      </ul>
      <p className="text-xs text-[var(--ink-2)]">Your phone’s contacts arrive on their own once the phone is set up under Other devices.</p>
    </div>
  );
}

/** What a refused file means (POST /api/contacts/import names it): not a vCard or CSV file, not UTF-8, or no cards in it. */
const IMPORT_FIELDS = { file: 'Harbour could not read cards from this file. Choose a vCard (.vcf) or CSV file saved as UTF-8 text.' };

export function ImportTab({ book, folder }: { book: string; folder: string }) {
  const [file, setFile] = useState<File | null>(null);
  const [onDuplicate, setOnDuplicate] = useState<OnDuplicate>('skip');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<string | null>(null);
  const refused = useRefusedField(IMPORT_FIELDS);
  const run = async () => {
    if (!file) return;
    setBusy(true);
    refused.clear();
    try {
      const sent = await importContacts(file, book, folder || undefined, onDuplicate);
      const answer = 'job' in sent ? await followImportJob(sent.job, (status) => setResult(`Importing… ${status.done} of ${status.total}`)) : sent;
      setResult(`Added ${answer.added}, merged ${answer.merged}, skipped ${answer.skipped}${answer.failed.length > 0 ? `, ${answer.failed.length} could not be read` : ''}.`);
      toastSuccess('Import done');
      await refreshBook(book);
    } catch (error) {
      const words = refused.fail(error, 'Could not import that file');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex flex-col gap-3.5">
      <label className="flex flex-col gap-1.5 text-[13px] text-[var(--ink-2)]">
        A vCard (.vcf) or CSV file
        <input {...refused.mark('file')} type="file" accept=".vcf,.csv,text/vcard,text/csv" onChange={(event) => setFile(event.target.files?.[0] ?? null)} className="text-[13px] text-[var(--ink)]" />
      </label>
      <RefusedNote text={refused.said('file')} />
      <div className="flex flex-col gap-1.5 text-[13px] text-[var(--ink-2)]">
        <span>When someone is already in Contacts</span>
        <Select aria-label="When someone is already in Contacts" value={onDuplicate} onChange={(value) => setOnDuplicate(value as OnDuplicate)} options={[{ value: 'skip', label: 'Skip them' }, { value: 'add', label: 'Add them anyway' }, { value: 'merge', label: 'Merge into the card' }]} />
      </div>
      <button type="button" disabled={!file || busy} onClick={() => void run()} className="h-9 self-start rounded-full bg-[var(--coral-strong)] px-4 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50">
        {busy ? 'Importing…' : 'Import'}
      </button>
      {result ? <p role="status" className="text-[13px] text-[var(--ink)]">{result}</p> : null}
      <p className="text-xs text-[var(--ink-2)]">They go into the book and folder chosen on the left. Android’s older vCards and the exports of Google Contacts and Outlook are read.</p>
    </div>
  );
}
