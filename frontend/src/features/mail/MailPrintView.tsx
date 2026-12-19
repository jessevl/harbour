/**
 * @file MailPrintView.tsx
 * @description The print view of a thread, `/mail/print/$threadId`: the subject, then each message with who sent it, to whom, when and its text, and the names of its attachments. It prints the text of a mail, not the sender's HTML, so nothing remote loads and a newsletter prints as readable lines. It reads each body with `peek`, so printing does not mark anything read. When every message is there the browser's print dialog opens once; "Print" opens it again and "Back" returns to the mail, and neither shows on paper. The rail, the pane and the docked bar are hidden by Frameer's print.css.
 * Used by: the `/mail/print/$threadId` route (MailPrintRoute).
 */
import { useEffect, useRef, useState } from 'react';
import { getRouteApi, useRouter } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons/LineIcon';
import { getBody, getThread } from '@/api/mailApi';
import type { MessageBody, ThreadDetail } from '@/api/mailTypes';
import { STAGE_SCROLL, stageScroll } from '@frameer/shell/parts';
import { displayName, messageWhen, recipientsLine, subjectOf } from '@/lib/mailSelect';
import { useToday } from '@/lib/useToday';
import { LinkedText } from '@/ui/LinkedText';

const BTN = 'inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3.5 text-[13px] font-semibold text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

const route = getRouteApi('/mail/print/$threadId');

/** The route's component: the thread id comes from the path. */
export function MailPrintRoute() {
  return <MailPrintView thread={route.useParams().threadId} />;
}

type Loaded = { detail: ThreadDetail; bodies: Record<string, MessageBody | null> };

function MailPrintView({ thread }: { thread: string }) {
  const router = useRouter();
  const today = useToday();
  const [loaded, setLoaded] = useState<Loaded | 'failed' | null>(null);
  const printed = useRef('');

  useEffect(() => {
    let live = true;
    (async () => {
      const detail = await getThread(thread);
      // One body failing leaves its message to its snippet; the rest still prints.
      const bodies = await Promise.all(detail.messages.map((m) => getBody(m.id, { peek: true, theme: 'light' }).catch(() => null)));
      if (live) setLoaded({ detail, bodies: Object.fromEntries(detail.messages.map((m, i) => [m.id, bodies[i] ?? null])) });
    })().catch(() => live && setLoaded('failed'));
    return () => {
      live = false;
    };
  }, [thread]);

  const ready = loaded !== null && loaded !== 'failed';
  useEffect(() => {
    if (!ready || printed.current === thread) return;
    printed.current = thread;
    // After the paint, so the dialog shows the mail and not a blank page.
    const id = window.setTimeout(() => window.print(), 50);
    return () => window.clearTimeout(id);
  }, [ready, thread]);

  if (loaded === 'failed') {
    return (
      <p role="status" className="px-8 py-10 text-sm text-[var(--ink-2)]" data-testid="print-missing">
        This mail is not there, or it is not yours to read.
      </p>
    );
  }
  if (loaded === null) {
    return (
      <p role="status" className="px-8 py-10 text-sm text-[var(--ink-2)]">
        Getting the mail ready to print…
      </p>
    );
  }
  const { detail, bodies } = loaded;
  return (
    <article {...stageScroll} data-print-page="" data-testid="mail-print" className={`mx-auto flex h-full w-full max-w-[760px] flex-col gap-6 overflow-y-auto px-8 pb-10 pt-[calc(var(--stage-top)+12px)] max-sm:px-4 print:p-0 ${STAGE_SCROLL}`}>
      <div data-print-hide="" className="flex items-center gap-2">
        <button type="button" className={BTN} onClick={() => router.history.back()}>
          Back
        </button>
        <button type="button" className={BTN} onClick={() => window.print()}>
          <LineIcon name="print" size={15} inherit />
          Print
        </button>
      </div>
      <h1 className="text-[26px] font-bold leading-tight tracking-[-0.02em] text-[var(--ink)]" data-testid="print-subject">
        {subjectOf(detail.thread.subject)}
      </h1>
      {detail.messages.map((m) => {
        const body = bodies[m.id];
        return (
          <section key={m.id} className="flex flex-col gap-3 border-t border-[var(--line-2)] pt-4 [break-inside:avoid-page]" data-testid="print-message">
            <header className="flex flex-col gap-0.5 text-[13.5px] text-[var(--ink-2)]">
              <b className="font-semibold text-[var(--ink)]">
                {m.from.me ? 'You' : displayName(m.from)}
                {m.from.address ? <span className="font-normal text-[var(--ink-2)]"> &lt;{m.from.address}&gt;</span> : null}
              </b>
              <span>To {recipientsLine(m.to)}{m.cc.length > 0 ? `, Cc ${recipientsLine(m.cc)}` : ''}</span>
              <span>{messageWhen(m.date, today)}</span>
            </header>
            <LinkedText text={body ? body.text : m.snippet} />
            {m.attachments.filter((a) => !a.inline).length > 0 ? (
              <p className="text-[13px] text-[var(--ink-2)]">Attachments: {m.attachments.filter((a) => !a.inline).map((a) => a.name).join(', ')}</p>
            ) : null}
          </section>
        );
      })}
    </article>
  );
}
