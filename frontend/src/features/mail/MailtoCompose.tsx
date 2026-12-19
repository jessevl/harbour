/**
 * @file MailtoCompose.tsx
 * @description `/mail/compose?to=<mailto URL>`, where the browser sends a `mailto:` link once Harbour is its mail handler (Settings › Mail accounts): it starts a new draft from the person's first account with the link's To, Cc, Bcc, subject and body (above the signature), then opens it on the compose page in place of this address, so Back does not start a second one. A draft that cannot be started or filled says so, with a way back to the Inbox.
 * Used by: the `/mail/compose/` route, as a lazy chunk.
 */
import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { createDraft, saveDraft } from '@/api/composeApi';
import { parseMailto, withMailtoBody } from '@/lib/mailto';

export function MailtoCompose({ link }: { link: string }) {
  const navigate = useNavigate();
  const [failed, setFailed] = useState('');
  const started = useRef(false);

  useEffect(() => {
    // One draft per visit, also when React runs the effect twice.
    if (started.current) return;
    started.current = true;
    const m = parseMailto(link);
    void (async () => {
      let id = '';
      try {
        const draft = await createDraft({ kind: 'new' });
        id = draft.id;
        const filled = m.to.length + m.cc.length + m.bcc.length > 0 || m.subject !== '' || m.body !== '';
        if (filled) {
          const body = m.body ? { text: '', html: withMailtoBody(draft.body.html, m.body) } : draft.body;
          await saveDraft(id, { account: draft.account, to: m.to, cc: m.cc, bcc: m.bcc, subject: m.subject, body, version: draft.version });
        }
      } catch {
        if (!id) {
          setFailed('A new mail could not be started from that link. Try again, or check that you have a mail account in Settings › Mail accounts.');
          return;
        }
        // The draft is there; the person fills in what the link said.
      }
      void navigate({ to: '/mail/compose/$draftId', params: { draftId: id }, replace: true });
    })();
  }, [link, navigate]);

  return (
    <div className="px-8 pt-[calc(var(--stage-top)+28px)] text-sm text-[var(--ink-2)]">
      {failed ? (
        <div role="alert" className="flex flex-col items-start gap-3">
          <p>{failed}</p>
          <Link to="/mail/$box" params={{ box: 'inbox' }} className="rounded-full border border-[var(--line-2)] px-4 py-2 text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            Go to the Inbox
          </Link>
        </div>
      ) : (
        <p role="status">Starting a new mail…</p>
      )}
    </div>
  );
}
