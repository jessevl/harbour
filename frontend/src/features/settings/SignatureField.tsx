/**
 * @file SignatureField.tsx
 * @description The signature of one mail account: a small rich editor (bold, italic, link, colour, size and one picture; the editor is a lazy chunk) with its letter count (2,000 at most, which the server refuses beyond) and a preview of the block as it lands under a new mail (`-- ` on its own line, then the words). It saves, as the compose set's HTML with the picture inside it, as you type (the editor waits a moment, and also saves when it loses focus or the page is left) when the signature changed, and says in words when that failed. A plain signature from before opens as paragraphs. The Home mailbox's signature is edited by either adult.
 * Used by: Settings › Mail accounts, one per account.
 */
import { lazy, Suspense, useState } from 'react';
import type { MailAccount } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';

const SignatureEditor = lazy(() => import('@/ui/rich/SignatureEditor').then((m) => ({ default: m.SignatureEditor })));

const SIGNATURE_MAX = 2000;

/** What a refused signature means (PATCH /api/mail/accounts/{id} names it). */
const SIGNATURE_FIELDS = { signature: `Keep the signature to ${SIGNATURE_MAX.toLocaleString('en')} letters, and a picture to 200 KB.` };

/** The signature's one picture (a data URI in its HTML), or '' when it has none. */
function pictureOf(html: string): string {
  return /<img\b[^>]*\bsrc="(data:image\/[^"]+)"/i.exec(html)?.[1] ?? '';
}

/** The plain text line by line, the "[picture: name]" line shown as the picture itself (its name is the alt text). */
function previewLines(plain: string, picture: string): Array<{ text: string; picture?: string; alt?: string }> {
  return plain.split('\n').map((text) => {
    const m = /^\[picture(?:: (.*))?\]$/.exec(text);
    return m && picture ? { text, picture, alt: m[1] || 'Logo' } : { text };
  });
}

export function SignatureField({ account }: { account: MailAccount }) {
  // The plain text as last saved (for the preview) and the letters now in the editor (for the count).
  const [plain, setPlain] = useState(account.signature);
  const [html, setHtml] = useState(account.signatureHtml);
  const [count, setCount] = useState(Array.from(account.signature).length);
  const [problem, setProblem] = useState('');
  const refused = useRefusedField(SIGNATURE_FIELDS, { focus: false });
  const label = account.home ? 'Signature of the Home mailbox' : `Signature of ${account.address}`;

  const save = (html: string, text: string): Promise<unknown> => {
    setPlain(text);
    setHtml(html);
    if (html === account.signatureHtml) return Promise.resolve();
    return useMailAccountsStore
      .getState()
      .saveSignature(account.id, html)
      .then((failed) => {
        if (failed) setProblem(refused.fail(failed.cause, 'The signature could not be saved. Try again in a moment.') ?? '');
        else {
          refused.clear();
          setProblem('');
        }
      });
  };

  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-end gap-3">
        <span className="text-xs tabular-nums text-[var(--ink-2)]" aria-live="polite">
          {count.toLocaleString('en')} / {SIGNATURE_MAX.toLocaleString('en')}
        </span>
      </div>
      <div className="rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-3 focus-within:ring-2 focus-within:ring-[var(--coral-line)]">
        <Suspense fallback={<p className="py-3 text-[13px] text-[var(--ink-2)]">Loading the editor…</p>}>
          <SignatureEditor initialHtml={account.signatureHtml} label={label} onCommit={save} onCount={setCount} />
        </Suspense>
      </div>
      <RefusedNote text={refused.said('signature')} live />
      {problem ? (
        <p role="status" className="text-[12.5px] text-[var(--ink-2)]">
          {problem}
        </p>
      ) : null}
      {plain.trim() ? (
        <figure aria-label="Preview of the signature" className="rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3 py-2">
          <div className="whitespace-pre-wrap font-sans text-[13px] text-[var(--ink-2)]">
            {'-- \n'}
            {previewLines(plain.trim(), pictureOf(html)).map((line, i) =>
              line.picture ? <img key={i} src={line.picture} alt={line.alt} data-testid="signature-preview-picture" className="my-1 block max-h-16 max-w-[160px] object-contain" /> : <span key={i}>{`${line.text}\n`}</span>,
            )}
          </div>
        </figure>
      ) : null}
    </div>
  );
}
