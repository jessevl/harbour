/**
 * @file FoundCard.tsx
 * @description "Found in this mail" and "Found in this thread": the card of findings above the body, each with its glass tile, title, line and one action, and the promise "Nothing is added until you say so." Accepting writes through the server (the calendar), Open goes to the event an accept made, Undo takes it back within 24 hours, and Add to Drift copies the task text for Drift (Drift has no quick-add address yet) and opens Drift in a new tab. It shows nothing when there is nothing to show.
 * Used by: the reader and the conversation.
 */
import { useEffect, useState } from 'react';
import { calendarName } from '@/lib/calendarDefault';
import { useShallow } from 'zustand/react/shallow';
import { getCollections } from '@/api/calendarApi';
import type { Finding } from '@/api/mailTypes';
import { findingRow, visibleFindings, type FindingAction } from '@/lib/mailFindings';
import { useHouseholdStore, selectPeople } from '@/stores/householdStore';
import { useMailStore } from '@/stores/mailStore';
import { FindingCard } from '@/ui/FindingCard';
import type { IcsCalendar } from '@/ui/IcsPickList';

async function copy(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // The clipboard can be refused (no permission, no secure context); the server has recorded the copy and Drift still opens.
  }
}

/** The calendars a calendar file's events can go to: the ones the person may write, read once when a file is offered. Family is the default and needs no entry. */
function useWritableCalendars(wanted: boolean): readonly IcsCalendar[] {
  const [calendars, setCalendars] = useState<readonly IcsCalendar[]>([]);
  useEffect(() => {
    if (!wanted) return;
    let live = true;
    getCollections()
      .then((all) => {
        if (live) setCalendars(all.filter((c) => c.kind === 'calendar' && !c.readOnly && c.computed === '' && !(c.family && c.slug === 'family')).map((c) => ({ id: c.id, name: calendarName(c) })));
      })
      .catch(() => undefined); // Without the list only the Family calendar is offered.
    return () => {
      live = false;
    };
  }, [wanted]);
  return calendars;
}

export function FoundCard({ findings, scope }: { findings: readonly Finding[]; scope: 'mail' | 'thread' }) {
  const people = useHouseholdStore(selectPeople);
  const { drift, busy } = useMailStore(useShallow((s) => ({ drift: s.drift, busy: s.busy })));
  // The open thread's events: an added finding opens the event it made.
  const events = useMailStore((s) => s.detail?.events);
  const shown = visibleFindings(findings);
  const calendars = useWritableCalendars(shown.some((f) => f.kind === 'ics' && f.state === 'offered'));
  if (shown.length === 0) return null;
  const store = useMailStore.getState();
  const act = async (finding: Finding, action: FindingAction) => {
    if (action === 'accept') await store.accept(finding.id);
    else if (action === 'tentative') await store.accept(finding.id, 'tentative');
    else if (action === 'declined') await store.accept(finding.id, 'declined');
    else if (action === 'dismiss') await store.dismiss(finding.id);
    else if (action === 'drift') {
      const result = await store.copyForDrift(finding.id);
      if (result) {
        await copy(result.text);
        if (result.url) window.open(result.url, '_blank', 'noopener,noreferrer');
      }
    }
  };
  return (
    <section aria-label={scope === 'mail' ? 'Found in this mail' : 'Found in this thread'} data-testid="found" className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper-2)] p-3">
      <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 px-1 pb-2">
        <h2 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{scope === 'mail' ? 'Found in this mail' : 'Found in this thread'}</h2>
        <p className="text-[12.5px] text-[var(--ink-2)]">{scope === 'thread' ? 'Kept up to date as the thread goes on.' : shown.some((f) => f.state === 'offered') ? 'Nothing is added until you say so.' : 'Nothing left to add.'}</p>
      </div>
      <ul className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
        {shown.map((finding) => (
          <FindingCard key={finding.id} row={findingRow(finding, { people, findings, drift: drift !== '', events })} busy={busy.includes(finding.id)} onAction={(action) => void act(finding, action)} onUndo={() => void store.undoFinding(finding.id)} calendars={calendars} onAddPicked={(uids, calendar) => void store.acceptIcs(finding.id, uids, calendar)} />
        ))}
      </ul>
    </section>
  );
}
