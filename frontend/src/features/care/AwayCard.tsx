/**
 * @file AwayCard.tsx
 * @description Away days for everyone (the plan's Away card): each stretch from today on, whoever is away ("Jelle · 23 Nov to 6 Dec", "Oma and Opa · 13 Nov"), with Remove for adults, and "Add away days", which opens the form with the person who opened it chosen. On an away day that person's drop-offs and pick-ups are open ("Who?"), the calendar says "Jelle away" and the dinner row counts them out.
 * Used by: the plan page.
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { toastError } from '@frameer/components';
import type { AwayRow } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { closedRange } from '@/lib/carePlaces';
import { requestErrorMessage } from '@/stores/authStore';
import { useCareStore } from '@/stores/careStore';
import { OUTLINE, QUIET } from '@/ui/care/careClasses';
import { joinNames, type PeopleById } from '@/ui/care/careWords';
import { useOpenCareForm } from './useCareForm';

interface Props {
  away: readonly AwayRow[];
  /** Who may be away: the adults and the helpers. */
  candidates: readonly Person[];
  people: PeopleById;
  me: string | null;
  canEdit: boolean;
  today: string;
}

/** "Jelle · 23 Nov to 6 Dec". */
function awayRowWords(row: AwayRow, people: PeopleById): string {
  const names = row.people.map((id) => people.get(id)?.name ?? '').filter((n) => n !== '');
  return `${joinNames(names) || 'Someone'} · ${closedRange(row)}`;
}

export function AwayCard({ away, candidates, people, me, canEdit, today }: Props) {
  const openForm = useOpenCareForm();
  const [removing, setRemoving] = useState('');
  const remove = async (row: AwayRow) => {
    setRemoving(row.id);
    try {
      await useCareStore.getState().removeAway(row.id);
    } catch (failure) {
      toastError(requestErrorMessage(failure, 'Could not take the away days off.'));
    } finally {
      setRemoving('');
    }
  };
  return (
    <section aria-label="Away" data-testid="away-card" id="away" className="flex min-w-0 flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3.5">
      <div>
        <h3 className="text-[15px] font-[650] text-[var(--ink)]">Away</h3>
        <p className="text-xs text-[var(--ink-2)]">On these days their drop-offs and pick-ups are open</p>
      </div>
      {away.length === 0 ? (
        <p className="text-[13px] text-[var(--ink-2)]">Nobody is away.</p>
      ) : (
        <ul aria-label="Away days" className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)]">
          {away.map((row) => {
            const words = awayRowWords(row, people);
            return (
              <li key={row.id} className="flex min-h-11 items-center gap-2.5 border-b border-[var(--line)] px-3 py-1.5 last:border-b-0">
                <LineIcon name="sun" size={16} className="text-[var(--ink-2)]" />
                <span className="min-w-0 flex-1 text-[13px] text-[var(--ink)]">{words}</span>
                {canEdit ? (
                  <button type="button" disabled={removing === row.id} onClick={() => void remove(row)} aria-label={`Remove away days: ${words}`} className={QUIET}>
                    Remove
                  </button>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      {canEdit && candidates.length > 0 ? (
        <button type="button" onClick={() => openForm({ kind: 'away', people: candidates, chosen: me ? [me] : [], today })} className={`${OUTLINE} self-start`}>
          <LineIcon name="sun" size={16} />
          Add away days
        </button>
      ) : null}
    </section>
  );
}
