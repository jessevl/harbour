/**
 * @file UpdatesRow.tsx
 * @description One Inbox: the Updates row at the top of the Inbox and the Updates view's head. The row folds everything under Updates into one link to `/mail/updates`: an icon tile in the avatars' column, "Updates", "12 new" in the conversations' count badge (the ink with the paper's colour on it; no coral dot, no bold: Updates stay quiet) and a line of who wrote the newest ones. A thread dropped on it goes under Updates. The Updates view's head is a Back link to the Inbox (a thread dropped on it comes back to the Inbox) and the view's name.
 * Used by: ThreadList.
 */
import { AppLink } from '@frameer/shell/AppLink';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { UpdatesSummary } from '@/api/mailTypes';
import { useChipDrop } from '@/lib/dnd/useMailDrops';
import { updatesNew, updatesSenders } from '@/lib/mailSelect';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { COUNT_BADGE } from './rowBadges';

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** The one row under which every Update waits; it lines up with the thread rows (the bell tile in the avatars' place, the words, the end). */
export function UpdatesRow({ summary, phone }: { summary: UpdatesSummary; phone: boolean }) {
  const compact = useMailPrefs((s) => s.listDensity === 'compact') && !phone;
  const drop = useChipDrop('updates');
  const senders = updatesSenders(summary.threads);
  const fresh = updatesNew(summary.unread);
  return (
    <div className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-1">
      <AppLink
        href="/mail/updates"
        title={`${summary.count} under Updates`}
        data-testid="updates-row"
        {...drop}
        className={`flex min-w-0 items-center rounded-[calc(var(--radius-list)-4px)] ${phone ? 'min-h-[56px] gap-2.5 py-2.5 pl-2 pr-3' : compact ? 'h-9 gap-2.5 pr-3' : 'gap-3 py-2 pl-2.5 pr-3'} hover:bg-[var(--hover)] focus-visible:ring-inset ${FOCUS}`}
      >
        {compact ? (
          <>
            {/* Compact rows lead with their dot column, outside their link with no gap after it, so the gap is taken back here; the bell sits in it. */}
            <span aria-hidden="true" className="-mr-2.5 flex w-8 flex-shrink-0 items-center justify-center text-[var(--ink-2)]">
              <LineIcon name="bell" size={16} inherit />
            </span>
            <span className="w-[150px] flex-shrink-0 text-sm font-medium text-[var(--ink)]">Updates</span>
          </>
        ) : (
          <span aria-hidden="true" className="flex size-[34px] flex-shrink-0 items-center justify-center rounded-[10px] bg-[var(--paper-3)] text-[var(--ink-2)]">
            <LineIcon name="bell" size={18} inherit />
          </span>
        )}{' '}
        <span className={`flex min-w-0 flex-1 ${compact ? 'items-center gap-[7px]' : 'flex-col'}`}>
          {compact ? null : <span className="text-sm font-medium leading-5 text-[var(--ink)]">Updates</span>}{' '}
          <span className={`truncate text-[13px] text-[var(--ink-2)] ${compact ? 'min-w-0 flex-1' : 'leading-[18px]'}`}>{senders}</span>
        </span>{' '}
        {/* The spaces keep the link's name the words as they read ("Updates PostNL, Bol.com 3 new"); a flex box draws none of them. */}
        {fresh ? (
          <span className={COUNT_BADGE} data-testid="updates-new">
            {fresh}
          </span>
        ) : null}
        <LineIcon name="chevronright" size={16} inherit aria-hidden="true" className="flex-shrink-0 text-[var(--ink-2)]" />
      </AppLink>
    </div>
  );
}

/** The Updates view's head: Back to the Inbox, then the view's name. */
export function UpdatesHead({ phone }: { phone: boolean }) {
  const drop = useChipDrop('inbox');
  return (
    <div className="flex min-w-0 items-center gap-1">
      <AppLink
        href="/mail/inbox"
        aria-label="Back to the Inbox"
        data-testid="updates-back"
        {...drop}
        className={`-ml-2 inline-flex flex-shrink-0 items-center gap-0.5 rounded-full pl-1 pr-2.5 text-[13.5px] text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)] ${phone ? 'h-11' : 'h-8'} ${FOCUS}`}
      >
        <LineIcon name="chevronleft" size={16} inherit />
        Inbox
      </AppLink>
      <h2 className="min-w-0 truncate text-[15px] font-medium text-[var(--ink)]">Updates</h2>
    </div>
  );
}
