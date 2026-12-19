/**
 * @file MailPane.tsx
 * @description The small parts Mail adds to the section pane: the count beside Drafts and Scheduled, and the coral plus that starts a new mail. The sidebar's sections are MailAccountTree (Accounts, with the folders under each account) and PinnedFolders; the folder and account menus are in paneMenus.
 * Used by: the section pane for Mail (docked, floating and in the phone's drawer), as a lazy chunk.
 */
import { useOpenDraft } from '@/lib/useOpenDraft';
import { ChromeIcon } from '@frameer/components';
import { useComposeStore } from '@/stores/composeStore';

/** The number beside Drafts and Scheduled in the pane (nothing when there are none). */
export function MailCount({ which }: { which: 'drafts' | 'scheduled' }) {
  const count = useComposeStore((s) => (which === 'drafts' ? s.drafts.length : s.outbox.filter((r) => r.sendAt !== null || r.state === 'failed').length));
  return count > 0 ? <span data-count className="text-[13px] tabular-nums text-[var(--ink-2)]">{count}</span> : null;
}

/** The pane's coral plus: starts a new mail from the person's first account and opens it. */
export function WriteMailButton() {
  const { startNew } = useOpenDraft();
  return (
    <button
      type="button"
      aria-label="Write a mail"
      title="Write a mail"
      onClick={() => void startNew()}
      className="flex h-8 w-8 max-md:h-11 max-md:w-11 items-center justify-center rounded-full text-[var(--coral-strong)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
    >
      <ChromeIcon name="plus" size={20} />
    </button>
  );
}
