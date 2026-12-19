/**
 * @file PhoneFold.tsx
 * @description On a phone the reader's extras share one row under the sender line: what was found in the mail, the event it made and the mailbox it is in ("1 found in this mail · In the calendar"); a tap opens them (the events, the found card, the mailbox tag) and a tap closes them, so the text starts in the first third of the screen. A mail with nothing found and no event shows only the mailbox tag, as a quiet line.
 * Used by: the thread pane on a phone.
 */
import { useState } from 'react';
import { ChromeIcon } from '@frameer/components';
import type { ThreadDetail } from '@/api/mailTypes';
import { foldParts, visibleFindings } from '@/lib/mailFindings';
import { Tag } from '@/ui/Tag';
import { FoundCard } from './FoundCard';
import { ThreadEvents } from './ThreadEvents';

export function PhoneFold({ detail, scope, tag }: { detail: ThreadDetail; scope: 'mail' | 'thread'; tag: string }) {
  const [open, setOpen] = useState(false);
  const offered = visibleFindings(detail.findings).some((f) => f.state === 'offered');
  const parts = foldParts(detail, scope);
  if (parts.length === 0) return null;
  return (
    <div data-testid="phone-fold">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((on) => !on)}
        className="flex min-h-11 w-full items-center gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper-2)] px-3 text-left text-[13px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      >
        {offered ? <span aria-hidden="true" className="h-2 w-2 flex-shrink-0 rounded-full bg-[var(--coral)]" /> : null}
        <span className="min-w-0 flex-1 truncate font-medium">{parts.join(' · ')}</span>
        <ChromeIcon name="chevronDown" size={16} aria-hidden="true" className={open ? 'rotate-180' : ''} />
      </button>
      {open ? (
        <div className="mt-2 flex flex-col gap-2.5">
          {tag ? <div><Tag label={`In ${tag}`} /></div> : null}
          <ThreadEvents events={detail.events} />
          <FoundCard findings={detail.findings} scope={scope} />
        </div>
      ) : null}
    </div>
  );
}
