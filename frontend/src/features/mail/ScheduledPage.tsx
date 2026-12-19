/**
 * @file ScheduledPage.tsx
 * @description Scheduled (`/mail/scheduled`, the seed's pane row): mail waiting for its time ("Sends Monday 07:30") with Cancel, and mail that did not go with the reason and Try again. A scheduled mail can be taken back until it sends; Cancel opens it as a draft again. Who it goes to reads as in Drafts ("Wil and Silke", a home as its members) from the row's draft, else the names the outbox kept. The rows never carry the text of a mail. Loading, a list that could not be read (with Try again) and nothing scheduled each say so.
 * Used by: the `/mail/scheduled` route.
 */
import { useNavigate } from '@tanstack/react-router';
import { toastError } from '@frameer/components';
import { undoSend } from '@/api/composeApi';
import type { Draft, OutboxRow } from '@/api/composeTypes';
import { nowIn } from '@/lib/calendarDates';
import { laterWords, sentNames } from '@/lib/compose';
import { subjectOf } from '@/lib/mailSelect';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import { useComposeStore } from '@/stores/composeStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { MailStatusLine } from './MailStatusLine';
import { TryAgain } from './TryAgain';
import { QuietEmpty } from '@/ui/QuietEmpty';

const BUTTON = 'inline-flex h-8 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** Who a row goes to: the first names of its draft's To and Cc, as Drafts says it; the outbox's own list when the draft is not at hand. */
function whoOf(row: OutboxRow, drafts: readonly Draft[]): string {
  const draft = row.draft ? drafts.find((d) => d.id === row.draft) : undefined;
  const names = draft ? sentNames([...draft.to, ...draft.cc]) : '';
  return names || sentNames(row.to.map((name) => ({ name, address: name, card: '', home: '', members: [] })));
}

function Row({ row, today, who }: { row: OutboxRow; today: string; who: string }) {
  const navigate = useNavigate();
  const failed = row.state === 'failed';
  const openDraft = async () => {
    try {
      // A failed row keeps its draft: open it as it is. Only a waiting row (or a failed one with no draft) is cancelled to get the draft back.
      const draft = failed && row.draft ? row.draft : await undoSend(row.id);
      await useComposeStore.getState().loadLists();
      if (draft) void navigate({ to: '/mail/compose/$draftId', params: { draftId: draft } });
    } catch {
      toastError('That could not be opened as a draft.');
    }
  };
  return (
    <li data-testid="scheduled-row" className="flex flex-wrap items-center gap-3 border-b border-[var(--line)] px-4 py-3 last:border-b-0">
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-semibold text-[var(--ink)]">{who || 'No one'}</p>
        <p className="truncate text-[13.5px] text-[var(--ink)]">{subjectOf(row.subject)}</p>
        <p className="text-[12.5px] text-[var(--ink-2)]">{failed ? `Not sent: ${row.error || 'the provider did not take it'}` : row.sendAt ? `Sends ${laterWords(row.sendAt, today)}` : 'Waiting to go'}</p>
      </div>
      {failed ? (
        <>
          <button type="button" className={BUTTON} onClick={() => void useComposeStore.getState().retry(row.id)}>
            Try again
          </button>
          <button type="button" className={BUTTON} onClick={() => void openDraft()}>
            Open draft
          </button>
        </>
      ) : (
        <button type="button" className={BUTTON} onClick={() => void openDraft()}>
          Cancel and edit
        </button>
      )}
    </li>
  );
}

export function ScheduledPage() {
  const outbox = useComposeStore((s) => s.outbox);
  const drafts = useComposeStore((s) => s.drafts);
  const loaded = useComposeStore((s) => s.draftsLoaded);
  const failed = useComposeStore((s) => s.listsFailed);
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const rows = outbox.filter((r) => r.sendAt !== null || r.state === 'failed');
  const today = nowIn(tz).date;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <StageCrumb label="Scheduled" />
      <section aria-label="Scheduled" {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        <div className="mx-auto flex max-w-[680px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
          <h1 className="text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Scheduled</h1>
          {!loaded ? (
            <p role="status" className="text-sm text-[var(--ink-2)]">
              Loading…
            </p>
          ) : failed && rows.length === 0 ? (
            <TryAgain testId="scheduled-failed" onRetry={() => void useComposeStore.getState().loadLists()}>
              What is scheduled could not be loaded.
            </TryAgain>
          ) : rows.length === 0 ? (
            <QuietEmpty section="mail" size="full" title="Nothing is scheduled" testId="scheduled-empty">
              Send later in the Send button&apos;s menu keeps a mail until its time.
            </QuietEmpty>
          ) : (
            <ul className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
              {rows.map((row) => (
                <Row key={row.id} row={row} today={today} who={whoOf(row, drafts)} />
              ))}
            </ul>
          )}
        </div>
      </section>
      <MailStatusLine />
    </div>
  );
}
