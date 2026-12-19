/**
 * @file MailLinksCard.tsx
 * @description The "Mail links" row of Settings › Mail accounts: opened, **Open mail links in Harbour** asks the browser to send `mailto:` links to Harbour (navigator.registerProtocolHandler, to `/mail/compose?to=%s`), and says beforehand what the browser will ask. The browser keeps the choice and never tells a page whether it was given, so after the press the card says how to check and how to undo it. A browser that cannot do this (Safari, most phones) is told so.
 * Used by: Settings › Mail accounts.
 */
import { useState } from 'react';
import { Row } from '@frameer/settings';
import { ROW_BUTTON } from '@frameer/settings';
import { canHandleMailto, MAILTO_HANDLER } from '@/lib/mailto';

export function MailLinksCard() {
  const [asked, setAsked] = useState<'no' | 'yes' | 'refused'>('no');
  const able = canHandleMailto();
  const ask = () => {
    try {
      navigator.registerProtocolHandler('mailto', `${window.location.origin}${MAILTO_HANDLER}`);
      setAsked('yes');
    } catch {
      setAsked('refused');
    }
  };
  return (
    <Row line="copylink" label="Mail links" hint="mailto: links open a new mail here" testId="mail-links">
      {able ? (
        <div className="flex flex-col items-start gap-2.5">
          <p className="text-[13px] text-[var(--ink-2)]">The browser asks: &ldquo;Allow {window.location.host} to open email links?&rdquo; Answer Allow.</p>
          <button type="button" className={ROW_BUTTON} onClick={ask}>
            Open mail links in Harbour
          </button>
          {asked === 'yes' ? (
            <p role="status" className="text-[13px] text-[var(--ink-2)]">
              Asked. If you allowed it, mail links open here; undo it in the browser&rsquo;s settings.
            </p>
          ) : null}
          {asked === 'refused' ? (
            <p role="alert" className="text-[13px] text-[var(--ink)]">
              The browser would not ask. It only does so for a page served over https.
            </p>
          ) : null}
        </div>
      ) : (
        <p className="text-[13px] text-[var(--ink-2)]">This browser does not let a web app open mail links. Chrome, Edge and Firefox on a computer do.</p>
      )}
    </Row>
  );
}
