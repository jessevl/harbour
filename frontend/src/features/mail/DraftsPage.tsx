/**
 * @file DraftsPage.tsx
 * @description Drafts (`/mail/drafts`, the seed's pane row "Drafts 1"): the person's unsent mails and the Home mailbox's (shared by the adults, with who started one that is not theirs), newest first, each with who it is for, its subject and the start of what is written; a row opens the draft in the compose window (on a phone, on the compose page). The list is the server's (the account's Drafts folder is the truth) and follows the account's realtime topic. Loading, a list that could not be read (with Try again) and no drafts each say so.
 * Used by: the `/mail/drafts` route.
 */
import type { Draft } from '@/api/composeTypes';
import { sentNames } from '@/lib/compose';
import { subjectOf } from '@/lib/mailSelect';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import { draftPreview } from '@/lib/draftWords';
import { useComposeStore } from '@/stores/composeStore';
import { selectPerson, useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { MailStatusLine } from './MailStatusLine';
import { TryAgain } from './TryAgain';
import { QuietEmpty } from '@/ui/QuietEmpty';

function words(draft: Draft): { who: string; subject: string; preview: string } {
  const who = sentNames([...draft.to, ...draft.cc]);
  const preview = draftPreview(draft.body.text);
  return { who: who || 'No one yet', subject: subjectOf(draft.subject), preview };
}

export function DraftsPage() {
  const drafts = useComposeStore((s) => s.drafts);
  const loaded = useComposeStore((s) => s.draftsLoaded);
  const failed = useComposeStore((s) => s.listsFailed);
  const household = useHouseholdStore((s) => s.household);
  const me = useMePerson();
  const { open } = useOpenDraft();
  const startedBy = (draft: Draft): string => (draft.writer && me && draft.writer !== me.id ? (selectPerson(household, draft.writer)?.name ?? 'someone else') : '');
  return (
    <div className="flex h-full min-h-0 flex-col">
      <StageCrumb label="Drafts" />
      <section aria-label="Drafts" {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        <div className="mx-auto flex max-w-[680px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
          <h1 className="max-md:sr-only text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Drafts</h1>
          {!loaded ? (
            <p role="status" className="text-sm text-[var(--ink-2)]">
              Loading your drafts…
            </p>
          ) : failed && drafts.length === 0 ? (
            <TryAgain testId="drafts-failed" onRetry={() => void useComposeStore.getState().loadLists()}>
              Your drafts could not be loaded.
            </TryAgain>
          ) : drafts.length === 0 ? (
            <QuietEmpty section="mail" size="full" title="No drafts" testId="drafts-empty">
              A mail you start and leave is kept here until you send it or discard it.
            </QuietEmpty>
          ) : (
            <ul className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
              {drafts.map((draft) => {
                const w = words(draft);
                const by = startedBy(draft);
                return (
                  <li key={draft.id} data-testid="draft-row" className="border-b border-[var(--line)] last:border-b-0">
                    <button type="button" onClick={() => open(draft.id)} className="flex w-full flex-col text-left gap-0.5 px-4 py-3 outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)]">
                      <span className="flex items-center gap-2 text-sm">
                        <b className="font-semibold text-[var(--ink)]">{w.who}</b>
                        <span className="rounded-full bg-[var(--coral-soft)] px-2 text-[11.5px] text-[var(--coral-ink)]">Draft</span>
                        {by ? <span className="text-[12.5px] text-[var(--ink-2)]">Started by {by} · Home mailbox</span> : null}
                      </span>
                      <span className="truncate text-[13.5px] text-[var(--ink)]">{w.subject}</span>
                      {w.preview ? <span className="truncate text-[13px] text-[var(--ink-2)]">{w.preview}</span> : null}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </section>
      <MailStatusLine />
    </div>
  );
}
